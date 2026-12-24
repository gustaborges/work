package extension

import (
	"context"
	"errors"
	"fmt"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/staging"
	"github.com/gustaborges/work/internal/workcontext"
)

const noneAdded = "none of its files were added"

// importerPhase runs the Importers made eligible by the links that exist now,
// after every Linker result was persisted. Each runs alone, so a later
// Importer's plan sees what an earlier one incorporated.
func (r *runner) importerPhase(ctx context.Context) {
	decisions, ambiguous := EligibleDiagnosed(r.c.Registry, plugin.RoleImporter, StartFinalized, r.subject())
	r.warnAmbiguous(ambiguous, OpImport)
	for _, d := range decisions {
		if !r.runImporter(ctx, d) {
			return
		}
	}
}

// runImporter starts one Importer against a private stage, then plans and
// incorporates whatever it wrote. It reports false when the run was
// interrupted and the remaining components must be skipped.
func (r *runner) runImporter(ctx context.Context, d Decision) bool {
	name := d.Component.QualifiedName()
	if r.interrupted(ctx, name, OpImport) {
		return false
	}
	r.emit(Event{Kind: Running, Component: name, Operation: OpImport})

	// Capture the real destination before invocation, just as automatic link
	// publication does.
	dir, snapshot := r.realPaths()
	result, err := ImportOne(ctx, ImportParams{Home: r.c.Home, Expected: workcontext.Context{State: r.state, WorkDir: dir, SnapshotPath: snapshot, WorktreePath: r.c.WorktreePath}, Component: d.Component, Select: selectAutomatic, Starter: r.c.Starter, Reload: func() (*registry.Registry, error) { return r.reload(ctx, d.Component) }})
	if result.Ran {
		r.report.Ran++
	}
	if err != nil {
		var failure *diag.Error
		if errors.As(err, &failure) && failure.Category == diag.Cancelled {
			r.interrupted(ctx, name, OpImport)
			return false
		}
		return r.warnImport(ctx, name, err)
	}
	n := result.Count
	if n > 0 {
		r.emit(Event{Kind: Imported, Component: name, Operation: OpImport, Count: n})
	}
	return true
}

// warnImport turns a failed import into its warning. It reports false when the
// failure was an interrupt, which ends the whole run.
func (r *runner) warnImport(ctx context.Context, name string, err error) bool {
	var category diag.Category
	if d, ok := errors.AsType[*diag.Error](err); ok {
		category = d.Category
	}
	switch category {
	case diag.ExtensionStartFailed, diag.ExtensionFailed, diag.ExtensionResponseInvalid:
		var failure *Failure
		if errors.As(err, &failure) {
			return r.warnRun(ctx, name, OpImport, noneAdded, failure.Err, ipc.Result{ExitCode: failure.ExitCode, Stderr: failure.Stderr, Exited: category != diag.ExtensionStartFailed})
		}
	case diag.ExtensionOutputRefused:
		r.warn(r.stagingWarning(name, err))
		return true
	}
	summary := "Work could not add its files; " + noneAdded
	if category == diag.ExtensionCleanupFailed {
		summary = "cleanup needs recovery; inspect the retained cause with WORK_DEBUG=1"
	}
	r.warn(r.warning(diag.WarnExtensionPersistFailed, name, OpImport, summary).WithCause(err))
	return true
}

// stagingWarning maps a failure to plan the output to its warning: a refusal
// names the relative path involved (which is about the refusal, not artifact
// content); anything else means Work could not inspect the stage.
func (r *runner) stagingWarning(component string, err error) diag.Warning {
	var ref *staging.Refusal
	if !errors.As(err, &ref) {
		return r.warning(diag.WarnExtensionPersistFailed, component, OpImport,
			"Work could not read the files it produced; "+noneAdded).WithCause(err)
	}
	var why string
	switch ref.Reason {
	case staging.Exists:
		why = fmt.Sprintf("it would overwrite %q", ref.Rel)
	case staging.Modified:
		why = fmt.Sprintf("%q was changed since it was imported", ref.Rel)
	case staging.ReservedPath:
		why = fmt.Sprintf("it would write %q, which Work reserves", ref.Rel)
	case staging.NotRegular:
		why = fmt.Sprintf("%q is not a regular file or a directory", ref.Rel)
	default:
		why = fmt.Sprintf("%q would land outside the Work", ref.Rel)
	}
	return r.warning(diag.WarnExtensionOutputRefused, component, OpImport, why+"; "+noneAdded).
		WithHint("Nothing in the Work was changed.").WithCause(err)
}
