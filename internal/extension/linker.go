package extension

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/lockfile"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/workcontext"
)

// startItem is the id of the one item a Linker is sent at start:finalized.
const startItem = "1"

// runLinker asks one Linker to discover its link, as a batch of one, and
// persists what it returns. It reports false when the run was interrupted and
// the remaining components must be skipped.
func (r *runner) runLinker(ctx context.Context, d Decision) bool {
	c := d.Component
	name := c.QualifiedName()
	if r.interrupted(ctx, name, OpDiscover) {
		return false
	}
	r.emit(Event{Kind: Running, Component: name, Operation: OpDiscover})

	var answers ipc.LinkerAnswers
	var res ipc.Result
	var err error
	invoke := func() error {
		in := ipc.LinkerInput{Items: []ipc.LinkerItem{{ID: startItem, Inputs: d.Inputs}}}
		answers, res, err = ipc.InvokeLinker(ctx, c.Target(r.c.Home.PluginsDir()), in)
		return err
	}
	if c.Revision != "" {
		err = adminstate.WithInvocation(ctx, r.c.Home, c, invoke)
	} else {
		err = invoke()
	}
	r.report.Ran++
	if err == nil {
		err = answers.Invalid[startItem]
	}
	if err != nil {
		return r.warnRun(ctx, name, OpDiscover, "no link was recorded", err, res)
	}
	// A value that arrives after the interrupt is discarded, not persisted.
	if r.interrupted(ctx, name, OpDiscover) {
		return false
	}
	found := answers.Results[startItem]
	if found.Error != "" {
		w := r.warning(diag.WarnExtensionFailed, name, OpDiscover,
			"it could not look for the link; no link was recorded")
		// A refresh asks only the Linkers that subscribe to it.
		if ok, _ := refreshDiscovery(r.c.Registry, c, r.subject()); ok {
			w = w.WithHint("Run `work refresh` to try again.")
		}
		r.warn(w.WithCause(&Failure{ExitCode: res.ExitCode, Stderr: res.Stderr, Err: errors.New(found.Error)}))
		return true
	}
	if found.Value == "" {
		// An empty answer is still a check, so lists do not ask again at once.
		// Losing that note costs one extra lookup, hence no warning.
		if err := r.persistCheck(ctx, c); err != nil {
			r.report.Diagnostics = append(r.report.Diagnostics, name+": the check was not recorded: "+err.Error())
		}
		return true
	}

	kept, err := r.persistLink(ctx, c, found)
	if err != nil {
		if r.interrupted(ctx, name, OpDiscover) {
			return false
		}
		hint := "Check that the Work's directory is writable, then start again."
		if errors.Is(err, lockfile.ErrTimeout) {
			hint = "Another work operation was using this Work; start again in a moment."
		}
		w := r.warning(diag.WarnExtensionPersistFailed, name, OpDiscover,
			"Work could not save the link it found; no link was recorded").
			WithHint(hint).
			WithCause(err)
		r.warn(w)
		return true
	}
	if !kept {
		r.emit(Event{Kind: Linked, Component: name, Operation: OpDiscover, Key: c.Key})
	}
	return true
}

// publishParams locates the Work for a commitment made on component's behalf.
func (r *runner) publishParams(ctx context.Context, component registry.Component) PublishParams {
	dir := r.c.WorkDir
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	snapshot := r.c.SnapshotPath
	if real, err := filepath.EvalSymlinks(filepath.Dir(snapshot)); err == nil {
		snapshot = filepath.Join(real, filepath.Base(snapshot))
	}
	return PublishParams{Home: r.c.Home, Expected: workcontext.Context{State: r.state, WorkDir: dir, SnapshotPath: snapshot}, Component: component, Operation: OpDiscover, Now: r.now, Reload: func() (*registry.Registry, error) { return r.reload(ctx, component) }}
}

// persistCheck records that component looked for its link and found nothing.
func (r *runner) persistCheck(ctx context.Context, component registry.Component) error {
	state, err := recordEmptyCheck(ctx, r.publishParams(ctx, component))
	if err == nil {
		r.state = state
	}
	return err
}

// persistLink stores a found link and its description under the per-Work lock,
// so a concurrent resume or archive cannot interleave with the
// read-modify-write, then records where it came from. It reports true when a
// value the user set in the meantime was kept instead. The snapshot is
// authoritative: a provenance failure is noted for WORK_DEBUG and does not undo
// the link.
func (r *runner) persistLink(ctx context.Context, component registry.Component, found ipc.LinkerResult) (bool, error) {
	p := r.publishParams(ctx, component)
	p.Value, p.Label, p.Status = found.Value, found.Label, found.Status
	if r.c.Index != nil {
		p.Record = func(_ workcontext.Context, entry projection.Provenance) error {
			return r.c.Index.RecordProvenance(entry)
		}
	}
	result, err := PublishLink(ctx, p)
	if err != nil {
		return false, err
	}
	r.state = result.State
	r.report.Diagnostics = append(r.report.Diagnostics, result.Diagnostics...)
	return result.Kept, nil
}

// FailureToken maps how a component's run failed to its stable warning token.
func FailureToken(err error, res ipc.Result) string { return classify(err, res) }

// classify maps how a component's run failed to its stable warning token.
func classify(err error, res ipc.Result) string {
	switch {
	case errors.Is(err, ipc.ErrInvalidResponse):
		return diag.WarnExtensionResponseInvalid
	case res.Exited:
		return diag.WarnExtensionFailed
	default:
		return diag.WarnExtensionStartFailed
	}
}
