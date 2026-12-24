package extension

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/lockfile"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/semconv"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
)

// lockTimeout is how long manual and automatic commitment wait for the per-Work
// lock, matching the archive and resume contention policy.
var lockTimeout = 3 * time.Second

// PublishParams captures the selected provider and Work before collection.
// Reload runs under the Work lock; Record is a best-effort postcommit trailer.
type PublishParams struct {
	Home      workhome.Home
	Expected  workcontext.Context
	Component registry.Component
	Operation string
	Value     string
	// Label and Status are what a discovering Linker reported about Value. A
	// manual link carries neither.
	Label  string
	Status *work.LinkStatus
	Reload func() (*registry.Registry, error)
	Record func(workcontext.Context, projection.Provenance) error
	Now    func() time.Time
	write  func(string, *work.State) error // deterministic commitment fault injection
}

// PublishResult describes a committed canonical link. Diagnostics concern
// operational provenance only and never turn a committed link into failure.
type PublishResult struct {
	State       *work.State
	Diagnostics []string
	// Kept reports that a discovery was dropped because the user had set the
	// link with `work link`; nothing was written.
	Kept bool
}

// PublishLink rereads the complete canonical state under the per-Work lock,
// replacing exactly one link and preserving concurrent unrelated publications.
// The previous value's description is discarded. A manual link pins the value,
// and a discovery never replaces a pinned one.
func PublishLink(ctx context.Context, p PublishParams) (PublishResult, error) {
	var result PublishResult
	id := p.Expected.State.Work.ID
	failure := func(err error) error {
		message, hint := "cannot save the link", "Check the Work directory is writable and retry."
		if errors.Is(err, lockfile.ErrTimeout) {
			message, hint = "another work operation is using this Work", "Try again in a moment."
		}
		return diag.Wrap(diag.LinkFailed, err, fmt.Sprintf("%s (%s) for Work %s: %s", p.Component.QualifiedName(), p.Operation, id, message)).WithHint(hint)
	}
	cancelled := func() error { return diag.Wrap(diag.Cancelled, ctx.Err(), "link cancelled") }
	if ctx.Err() != nil {
		return result, cancelled()
	}
	if err := semconv.ValidLinkValue(p.Value); err != nil {
		return result, diag.Wrap(diag.Usage, err, "supply a non-empty link value")
	}
	target, release, err := lockTarget(ctx, p)
	if err != nil {
		if errors.Is(err, errCommitLock) {
			return result, failure(err)
		}
		return result, err
	}
	defer release()
	current, linkKey := target.context, target.key
	now := p.Now
	if now == nil {
		now = time.Now
	}
	if p.Operation == OpDiscover {
		if current.State.LinkDetails[linkKey].Pinned {
			return PublishResult{State: current.State, Kept: true}, nil
		}
		current.State.SetLink(linkKey, p.Value, false)
		current.State.RecordCheck(linkKey, p.Label, p.Status, now())
	} else {
		current.State.SetLink(linkKey, p.Value, true)
	}
	if ctx.Err() != nil {
		return result, cancelled()
	}
	write := p.write
	if write == nil {
		write = func(path string, s *work.State) error { return work.WriteContext(ctx, path, s) }
	}
	if err := write(current.SnapshotPath, current.State); err != nil {
		if ctx.Err() != nil {
			return result, cancelled()
		}
		return result, failure(err)
	}
	// Rename is the commitment point: later cancellation is successful.
	result.State = current.State
	if p.Record != nil {
		entry := projection.Provenance{WorkID: id, Section: "links", Key: linkKey, SourceComponent: p.Component.QualifiedName(), SourceOperation: p.Operation, RecordedAt: now().UTC().Format(time.RFC3339)}
		if err := p.Record(current, entry); err != nil {
			result.Diagnostics = append(result.Diagnostics, fmt.Sprintf("%s: link provenance was not recorded: %v", p.Component.QualifiedName(), err))
		}
	}
	return result, nil
}

// errCommitLock marks a failure to take the Work lock or to identify the
// provider, which PublishLink reports as a failed link.
var errCommitLock = errors.New("cannot commit to the Work")

type commitTarget struct {
	context workcontext.Context
	// key is the stored link key the component publishes.
	key string
}

// lockTarget takes the per-Work lock and, under it, revalidates the component
// and rereads the Work. The returned release must be called when err is nil.
func lockTarget(ctx context.Context, p PublishParams) (commitTarget, func(), error) {
	var target commitTarget
	cancelled := func() error { return diag.Wrap(diag.Cancelled, ctx.Err(), "link cancelled") }
	release, err := lockfile.AcquireContext(ctx, p.Home.WorkLockPath(p.Expected.State.Work.ID), lockTimeout)
	if err != nil {
		if ctx.Err() != nil {
			return target, nil, cancelled()
		}
		return target, nil, fmt.Errorf("%w: %w", errCommitLock, err)
	}
	fail := func(err error) (commitTarget, func(), error) {
		release()
		return commitTarget{}, nil, err
	}
	// Revalidation happens after waiting, never by selecting a replacement.
	if p.Reload == nil {
		return fail(fmt.Errorf("%w: provider catalog unavailable", errCommitLock))
	}
	reg, err := p.Reload()
	if err != nil {
		return fail(err)
	}
	if p.Operation == OpLink {
		latest, err := ResolveManual(reg, plugin.RoleLinker, p.Component.QualifiedName())
		if err != nil {
			return fail(err)
		}
		if latest.Key != p.Component.Key {
			return fail(diag.New(diag.ManualComponentUnavailable, "the selected manual Linker's key has changed; select it again"))
		}
	} else if semconv.ValidatePublished(p.Component.Provider.Plugin, p.Component.Key) != nil {
		return fail(fmt.Errorf("%w: invalid published key", errCommitLock))
	}
	target.context, err = publicationContext(ctx, p.Expected)
	if err != nil {
		return fail(err)
	}
	pkg, ok := reg.PackageByProvider(p.Component.Provider)
	if !ok {
		return fail(diag.New(diag.ManualComponentUnavailable, "the publishing plugin is no longer installed; select it again"))
	}
	// A private key is stored against the publishing source instance so a
	// homonymous provider, or a re-registered source, never reads or overwrites it.
	target.key = semconv.BindPublished(p.Component.Provider, pkg.Provenance.RegistrationID, p.Component.Key)
	return target, release, nil
}

// recordEmptyCheck saves that p.Component looked for its link and found
// nothing. A link already present is left as it is.
func recordEmptyCheck(ctx context.Context, p PublishParams) (*work.State, error) {
	target, release, err := lockTarget(ctx, p)
	if err != nil {
		return nil, err
	}
	defer release()
	current := target.context
	if _, linked := current.State.Links[target.key]; linked {
		return current.State, nil
	}
	now := p.Now
	if now == nil {
		now = time.Now
	}
	current.State.RecordCheck(target.key, "", nil, now())
	if err := work.WriteContext(ctx, current.SnapshotPath, current.State); err != nil {
		return nil, err
	}
	return current.State, nil
}

func publicationContext(ctx context.Context, expected workcontext.Context) (workcontext.Context, error) {
	path := filepath.Join(expected.WorkDir, "work-state.json")
	if expected.SnapshotPath != path {
		return workcontext.Context{}, diag.New(diag.SnapshotUnreadable, "the captured snapshot path has changed")
	}
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		// The old directory is never recreated or redirected into the archive.
		workspace := filepath.Dir(filepath.Dir(expected.WorkDir))
		found, lookupErr := workcontext.ByID(ctx, workspace, expected.State.Work.ID, nil)
		if lookupErr == nil && found.State.Work.Status == work.StatusArchived {
			return workcontext.Context{}, diag.New(diag.TargetArchived, "that Work was archived before enrichment commitment")
		}
		if lookupErr != nil && diag.ExitCode(lookupErr) != diag.TargetNotFound.Code {
			return workcontext.Context{}, lookupErr
		}
		return workcontext.Context{}, diag.New(diag.TargetNotFound, "the active Work destination disappeared; enter an active Work and retry")
	}
	current, err := workcontext.Read(expected.WorkDir)
	if err != nil {
		return workcontext.Context{}, err
	}
	if current.WorkDir != expected.WorkDir || current.State.Work.ID != expected.State.Work.ID {
		return workcontext.Context{}, diag.New(diag.SnapshotUnreadable, "the Work directory or identity changed before enrichment commitment")
	}
	if current.State.Work.Status == work.StatusArchived {
		return workcontext.Context{}, diag.New(diag.TargetArchived, "that Work was archived before enrichment commitment")
	}
	if filepath.Base(filepath.Dir(current.WorkDir)) != current.State.Work.Area() {
		return workcontext.Context{}, diag.New(diag.SnapshotUnreadable, "the Work is not in the area its snapshot belongs to")
	}
	return current, nil
}
