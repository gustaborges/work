package review

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/id"
	"github.com/gustaborges/work/internal/lockfile"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/reconcile"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
)

// workLockTimeout matches the contention policy of the other writers of a Work.
const workLockTimeout = 3 * time.Second

// Spec is everything a review area is made of. Every value is already validated
// and the commits already fetched into the repository.
type Spec struct {
	Home      workhome.Home
	Workspace string
	// SourceRepo is the user's clone of the target repository.
	SourceRepo string
	// Name is the folder name part the Starter gave, possibly empty.
	Name string
	// Starter is recorded in work.starter and StarterComponent as the source of
	// the links and metadata.
	Starter, StarterComponent string
	// Branch names the pull request's head; no local branch is created for it.
	Branch, TargetBranch string
	Commits              Commits
	// Links must hold work.ReviewLinkKey.
	Links map[string]string
	Meta  map[string]any
	// Now, when zero, defaults to the current time.
	Now time.Time
}

// failPoint reports whether WORK_FAIL_AT names step.
func failPoint(step string) error {
	if os.Getenv("WORK_FAIL_AT") == step {
		return errors.New("injected failure at step: " + step)
	}
	return nil
}

func materializationFailed(err error, msg string) *diag.Error {
	return diag.Wrap(diag.MaterializationFailed, err, msg)
}

// Create makes a new review area. Any failure or cancellation leaves no folder,
// worktree or index row behind. The caller holds the review lock.
func Create(ctx context.Context, s Spec) (Area, error) {
	dir, err := NewDir(s.Workspace, filepath.Base(s.SourceRepo), s.Name, s.Branch, s.Links[work.ReviewLinkKey])
	if err != nil {
		return Area{}, err
	}
	now := s.now()
	state := s.state(id.New(now), now.Format(time.RFC3339), now)
	a := Area{Dir: dir, State: state}
	repo := gitx.Open(s.SourceRepo)

	var undo []func()
	fail := func(err error) (Area, error) {
		for _, u := range slices.Backward(undo) {
			u()
		}
		if ctx.Err() != nil {
			return Area{}, diag.Wrap(diag.Cancelled, ctx.Err(), "review cancelled")
		}
		return Area{}, err
	}
	step := func(name string, do func() error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := failPoint(name); err != nil {
			return err
		}
		return do()
	}

	if err := step("review-dir", func() error {
		if err := os.MkdirAll(Root(s.Workspace), 0o755); err != nil {
			return err
		}
		return os.Mkdir(dir, 0o755)
	}); err != nil {
		return fail(materializationFailed(err, "cannot create the review directory"))
	}
	undo = append(undo, func() { _ = os.RemoveAll(dir) })

	if err := step("review-worktree", func() error { return repo.WorktreeAddDetached(a.Worktree(), s.Commits.Head) }); err != nil {
		return fail(materializationFailed(err, "cannot check the pull request out"))
	}
	undo = append(undo, func() { _ = repo.WorktreeRemove(a.Worktree()) })

	if err := step("review-snapshot", func() error { return work.Write(a.SnapshotPath(), state) }); err != nil {
		return fail(materializationFailed(err, "cannot write work-state.json"))
	}
	if err := step("review-index", func() error { return s.index(a) }); err != nil {
		return fail(materializationFailed(err, "cannot record the review"))
	}
	return a, nil
}

// Rebuild empties an existing area and fills it again from s, keeping its
// folder, identity and creation time. Everything remote has happened before, so
// once it starts it ignores cancellation; if it is interrupted the old snapshot
// still identifies the review and running it again repairs the area. The caller
// holds the review lock.
func Rebuild(ctx context.Context, old Area, s Spec) (Area, error) {
	release, err := lockWork(ctx, s.Home, old.State.Work.ID)
	if err != nil {
		return Area{}, err
	}
	defer release()
	if ctx.Err() != nil {
		return Area{}, diag.Wrap(diag.Cancelled, ctx.Err(), "review cancelled")
	}

	// Read again under the lock: a link or an import may have been written.
	current, err := Load(old.Dir)
	if err != nil || current.State.Work.ID != old.State.Work.ID {
		return Area{}, diag.Wrap(diag.SnapshotUnreadable, err, "the review changed before it could be rebuilt")
	}
	state := s.state(current.State.Work.ID, current.State.Work.CreatedAt, s.now())
	for key, value := range state.Links {
		if details, ok := current.State.LinkDetails[key]; ok && current.State.Links[key] == value {
			details.Pinned = details.Pinned || key == work.ReviewLinkKey
			state.LinkDetails[key] = details
		}
	}
	a := Area{Dir: current.Dir, State: state}

	if HoldsCurrentDir(a.Dir) {
		if err := os.Chdir(a.Dir); err != nil {
			return Area{}, materializationFailed(err, "cannot enter the review directory")
		}
	}
	removeWorktree(a.Worktree())
	err = failPoint("review-rebuild")
	if err == nil {
		err = emptyExceptSnapshot(a.Dir)
	}
	if err != nil {
		return Area{}, materializationFailed(err, "cannot clear the review directory").WithHint("Run the review again to repair it.")
	}
	if err := gitx.Open(s.SourceRepo).WorktreeAddDetached(a.Worktree(), s.Commits.Head); err != nil {
		return Area{}, materializationFailed(err, "cannot check the pull request out").WithHint("Run the review again to repair it.")
	}
	if err := work.Write(a.SnapshotPath(), state); err != nil {
		return Area{}, materializationFailed(err, "cannot write work-state.json").WithHint("Run the review again to repair it.")
	}
	// The snapshot is committed; a stale index repairs itself from it.
	_ = s.index(a)
	return a, nil
}

func (s Spec) now() time.Time {
	if s.Now.IsZero() {
		return time.Now().UTC()
	}
	return s.Now.UTC()
}

func (s Spec) state(workID, createdAt string, now time.Time) *work.State {
	state := &work.State{
		Schema: work.Schema,
		Work: work.WorkSection{
			ID: workID, Status: work.StatusInProgress, StartMode: work.StartModeReview, Starter: s.Starter,
			Branch: s.Branch, BaseBranch: s.TargetBranch, BaseCommit: s.Commits.Base, HeadCommit: s.Commits.Head,
			CreatedAt: createdAt, LastAccessedAt: now.Format(time.RFC3339),
		},
		Meta:        maps.Clone(s.Meta),
		Links:       maps.Clone(s.Links),
		LinkDetails: map[string]work.LinkDetails{},
	}
	if state.Meta == nil {
		state.Meta = map[string]any{}
	}
	state.SetLink(work.ReviewLinkKey, s.Links[work.ReviewLinkKey], true)
	return state
}

// index writes the area's row and the Starter as the source of what it
// published, from the same state as the snapshot.
func (s Spec) index(a Area) error {
	db, err := projection.Open(s.Home.DBFile())
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		return err
	}
	// A row left by a folder deleted by hand would claim the same path.
	rows, err := db.List()
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.DirPath == a.Dir && r.ID != a.State.Work.ID {
			if err := db.Delete(r.ID); err != nil {
				return err
			}
		}
	}
	var provenance []projection.Provenance
	for section, keys := range map[string][]string{
		"links": slices.Sorted(maps.Keys(s.Links)),
		"meta":  slices.Sorted(maps.Keys(s.Meta)),
	} {
		for _, key := range keys {
			provenance = append(provenance, projection.Provenance{
				WorkID: a.State.Work.ID, Section: section, Key: key,
				SourceComponent: s.StarterComponent, SourceOperation: "start", RecordedAt: a.State.Work.LastAccessedAt,
			})
		}
	}
	return db.UpsertWithProvenance(reconcile.SnapshotRow(a.State, a.Dir), provenance)
}

func lockWork(ctx context.Context, h workhome.Home, workID string) (func(), error) {
	release, err := lockfile.AcquireContext(ctx, h.WorkLockPath(workID), workLockTimeout)
	switch {
	case errors.Is(err, lockfile.ErrTimeout):
		return nil, diag.New(diag.MaterializationFailed, "another work operation is using this Work; try again in a moment")
	case ctx.Err() != nil:
		return nil, diag.Wrap(diag.Cancelled, ctx.Err(), "review cancelled")
	case err != nil:
		return nil, materializationFailed(err, "cannot lock the Work")
	}
	return release, nil
}
