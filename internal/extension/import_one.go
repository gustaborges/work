package extension

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/lockfile"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/staging"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
)

// ImportParams captures one provider and canonical destination.
type ImportParams struct {
	Home      workhome.Home
	Expected  workcontext.Context
	Component registry.Component
	Reload    func() (*registry.Registry, error)
	// Select re-reads the chosen component from reg, under the caller's policy
	// for why it may run; nil means SelectManual. ImportOne calls it before the
	// Importer runs and again under the Work lock.
	Select Select
	// Starter resolves the inputs and subscriptions that depend on it. Only
	// automatic imports have one.
	Starter registry.Component
	// Into overrides the folder the component declares for its files.
	Into string
	// Started, when set, runs once validation has passed and just before the
	// Importer is invoked, so callers announce only work that actually begins.
	Started      func()
	invoke       func(context.Context, ipc.Target, ipc.ImporterInput) (ipc.Result, error)
	remove       func(*staging.Stage) error
	apply        func(context.Context, staging.Plan) (*staging.Applied, error)
	beforeCommit func()
	afterCommit  func()
}

// Select finds the Importer qualified in reg if it may still run for s. It
// reports false when it may not.
type Select func(reg *registry.Registry, s Subject, qualified string) (registry.Component, bool, error)

// SelectManual chooses an Importer the user asked for by name.
func SelectManual(reg *registry.Registry, _ Subject, qualified string) (registry.Component, bool, error) {
	c, err := ResolveManual(reg, plugin.RoleImporter, qualified)
	return c, err == nil, err
}

// selectAutomatic chooses an Importer that still subscribes to start:finalized.
func selectAutomatic(reg *registry.Registry, s Subject, qualified string) (registry.Component, bool, error) {
	for _, d := range Eligible(reg, plugin.RoleImporter, StartFinalized, s) {
		if d.Component.QualifiedName() == qualified {
			return d.Component, true, nil
		}
	}
	return registry.Component{}, false, nil
}

// ImportResult reports only committed entries and whether invocation began.
type ImportResult struct {
	// Count is the files and directories newly created; Replaced is the files
	// whose content changed.
	Count, Replaced int
	Ran             bool
}

var importMessages = map[diag.Category]string{
	diag.Cancelled:                  "import cancelled",
	diag.ManualComponentUnavailable: "the selected provider changed; select it again",
	diag.RequiredInputMissing:       "the Importer declares an input Work cannot read",
	diag.ExtensionStartFailed:       "the Importer could not be started",
	diag.ExtensionFailed:            "the Importer exited unsuccessfully",
	diag.ExtensionResponseInvalid:   "the Importer returned an invalid response",
	diag.ExtensionOutputRefused:     "unsafe or colliding output was refused",
	diag.ExtensionPersistFailed:     "the files could not be incorporated",
	diag.ExtensionCleanupFailed:     "cleanup or rollback needs recovery",
}

// ImportOne runs outside the Work lock, then validates, applies, cleans and
// commits under that lock. Saving the import record in the snapshot is the commit
// point for added and replaced files. Cleanup and compensation never use
// cancelled ctx.
func ImportOne(ctx context.Context, p ImportParams) (result ImportResult, err error) {
	failure := func(cat diag.Category, cause error) error {
		hint := "Check the plugin and Work directory; use WORK_DEBUG=1 for details."
		message := importMessages[cat]
		var refusal *staging.Refusal
		if cat == diag.ExtensionOutputRefused && errors.As(cause, &refusal) {
			message += ": " + strings.TrimPrefix(refusal.Error(), "staging: ")
		}
		switch {
		case cat == diag.ExtensionCleanupFailed:
			hint = "Cleanup could not finish. Use WORK_DEBUG=1 to inspect unresolved paths and removal errors before retrying."
		case errors.Is(cause, lockfile.ErrTimeout):
			message, hint = "another work operation is using this Work", "Try again in a moment."
		}
		return diag.Wrapf(cat, cause, "%s (import) for Work %s: %s", p.Component.QualifiedName(), p.Expected.State.Work.ID, message).WithHint(hint)
	}
	var reg *registry.Registry
	validate := func() (workcontext.Context, registry.Component, error) {
		if ctx.Err() != nil {
			return workcontext.Context{}, registry.Component{}, failure(diag.Cancelled, ctx.Err())
		}
		current, err := publicationContext(ctx, p.Expected)
		if err != nil {
			return current, registry.Component{}, err
		}
		reg, err = p.Reload()
		if err != nil {
			return current, registry.Component{}, err
		}
		choose := p.Select
		if choose == nil {
			choose = SelectManual
		}
		c, ok, err := choose(reg, Subject{State: current.State, WorktreePath: current.WorktreePath, Starter: p.Starter}, p.Component.QualifiedName())
		if err != nil {
			return current, c, err
		}
		if !ok {
			return current, c, failure(diag.ManualComponentUnavailable, nil)
		}
		if !reflect.DeepEqual(c, p.Component) {
			return current, c, failure(diag.ManualComponentUnavailable, fmt.Errorf("provider changed"))
		}
		return current, c, nil
	}
	current, c, err := validate()
	if err != nil {
		return result, err
	}
	inputs, missing, err := ResolveInputs(reg, c.Provider, c.Inputs, Subject{State: current.State, WorktreePath: current.WorktreePath, Starter: p.Starter})
	if err != nil {
		return result, failure(diag.RequiredInputMissing, err)
	}
	if len(missing) > 0 {
		return result, diag.Newf(diag.RequiredInputMissing, "%s (import) for Work %s: required inputs missing: %s; associate required links with `work link LINKER VALUE` or supply declared metadata", c.QualifiedName(), current.State.Work.ID, strings.Join(missing, ", ")).WithHint("Only declared present inputs are sent to the Importer; no discovery runs automatically.")
	}
	stage, err := staging.NewStage()
	if err != nil {
		return result, failure(diag.ExtensionPersistFailed, err)
	}
	remove := p.remove
	if remove == nil {
		remove = func(s *staging.Stage) error { return s.Remove() }
	}
	cleaned := false
	var applied *staging.Applied
	var release func()
	defer func() {
		if !cleaned {
			if e := remove(stage); e != nil {
				err = failure(diag.ExtensionCleanupFailed, errors.Join(err, e))
			}
		}
		if err != nil && applied != nil {
			if e := applied.Rollback(); e != nil {
				err = failure(diag.ExtensionCleanupFailed, errors.Join(err, e))
			}
			result.Count = 0
		}
		if release != nil {
			release()
		}
	}()
	invoke := p.invoke
	if invoke == nil {
		invoke = ipc.InvokeImporter
	}
	result.Ran = true
	if p.Started != nil {
		p.Started()
	}
	var res ipc.Result
	var runErr error
	call := func() error {
		res, runErr = invoke(ctx, c.Target(p.Home.PluginsDir()), ipc.ImporterInput{Inputs: inputs, OutputDir: stage.Dir})
		return runErr
	}
	if c.Revision != "" {
		runErr = adminstate.WithInvocation(ctx, p.Home, c, call)
	} else {
		runErr = call()
	}
	if runErr != nil {
		// Importers have no committed-cleanup step, so only the states that make
		// the provider itself unusable map to manual-component-unavailable.
		if diag.ExitCode(runErr) == diag.AdministrationConflict.Code || diag.ExitCode(runErr) == diag.AdministrationRecoveryRequired.Code || diag.ExitCode(runErr) == diag.AdministrationBusy.Code {
			return result, failure(diag.ManualComponentUnavailable, runErr)
		}
		cat := diag.ExtensionStartFailed
		switch {
		case ctx.Err() != nil:
			cat = diag.Cancelled
		case errors.Is(runErr, ipc.ErrInvalidResponse):
			cat = diag.ExtensionResponseInvalid
		case res.Exited:
			cat = diag.ExtensionFailed
		}
		return result, failure(cat, &Failure{ExitCode: res.ExitCode, Stderr: res.Stderr, Err: runErr})
	}
	release, err = lockfile.AcquireContext(ctx, p.Home.WorkLockPath(current.State.Work.ID), lockTimeout)
	if err != nil {
		if ctx.Err() != nil {
			return result, failure(diag.Cancelled, ctx.Err())
		}
		return result, failure(diag.ExtensionPersistFailed, err)
	}
	current, _, err = validate()
	if err != nil {
		return result, err
	}
	pkg, ok := reg.PackageByProvider(c.Provider)
	if !ok {
		return result, failure(diag.ManualComponentUnavailable, fmt.Errorf("provider package is not installed"))
	}
	owner := work.ImportRecord{Importer: c.QualifiedName(), RegistrationID: pkg.Provenance.RegistrationID}
	if err := stage.Place(cmp.Or(p.Into, c.Into)); err != nil {
		return result, failure(diag.ExtensionPersistFailed, err)
	}
	plan, err := staging.Build(stage.Dir, current.WorkDir, ownedFiles(current.State, owner))
	classify := func(err error) error {
		cat := diag.ExtensionPersistFailed
		var refusal *staging.Refusal
		if errors.As(err, &refusal) {
			cat = diag.ExtensionOutputRefused
		} else if ctx.Err() != nil {
			cat = diag.Cancelled
		}
		return failure(cat, err)
	}
	if err != nil {
		return result, classify(err)
	}
	apply := p.apply
	if apply == nil {
		apply = func(ctx context.Context, plan staging.Plan) (*staging.Applied, error) { return plan.ApplyContext(ctx) }
	}
	applied, err = apply(ctx, plan)
	if err != nil {
		return result, classify(err)
	}
	if err := remove(stage); err != nil {
		return result, failure(diag.ExtensionCleanupFailed, err)
	}
	cleaned = true
	if p.beforeCommit != nil {
		p.beforeCommit()
	}
	if ctx.Err() != nil {
		return result, failure(diag.Cancelled, ctx.Err())
	}
	if len(applied.Written) > 0 {
		recordImports(current.State, owner, applied.Written)
		if err := work.WriteContext(ctx, current.SnapshotPath, current.State); err != nil {
			return result, classify(err)
		}
	}
	if err := applied.Commit(); err != nil {
		return result, failure(diag.ExtensionPersistFailed, err)
	}
	result.Count, result.Replaced = applied.Created, applied.Replaced
	if p.afterCommit != nil {
		p.afterCommit()
	}
	return result, nil
}

// ownedFiles returns the path to hash map of the files owner, ignoring its
// SHA256, last wrote.
func ownedFiles(st *work.State, owner work.ImportRecord) map[string]string {
	owned := map[string]string{}
	for rel, r := range st.Imports {
		if r.Importer == owner.Importer && r.RegistrationID == owner.RegistrationID {
			owned[rel] = r.SHA256
		}
	}
	return owned
}

// recordImports makes owner the owner of every written file. Other entries that
// differ only in letter case are dropped, so a case-insensitive filesystem
// cannot leave two owners for one file.
func recordImports(st *work.State, owner work.ImportRecord, written map[string]string) {
	maps.DeleteFunc(st.Imports, func(rel string, _ work.ImportRecord) bool {
		for w := range written {
			if strings.EqualFold(rel, w) {
				return true
			}
		}
		return false
	})
	if st.Imports == nil {
		st.Imports = map[string]work.ImportRecord{}
	}
	for rel, sum := range written {
		owner.SHA256 = sum
		st.Imports[rel] = owner
	}
}
