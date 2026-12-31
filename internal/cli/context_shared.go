package cli

import (
	"context"
	"os"
	"path/filepath"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/extension"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/reconcile"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/spf13/cobra"
)

// contextIO uses the caller's streams; domain operations never own rendering.
func contextIO(cmd *cobra.Command) present.IO {
	return present.IO{In: cmd.InOrStdin(), UI: cmd.ErrOrStderr()}
}

// loadContextGlobals reads only; unlike setup commands it never bootstraps.
func loadContextGlobals() (workhome.Home, *config.Config, *registry.Registry, error) {
	home, err := workhome.Resolve()
	if err != nil {
		return workhome.Home{}, nil, nil, diag.Wrap(diag.BootstrapFailed, err, "cannot locate the Work home directory")
	}
	s, err := adminstate.Read(context.Background(), home)
	if err != nil {
		return home, nil, nil, err
	}
	return home, s.Config, s.Registry, nil
}

// resolveContext deliberately bypasses all global reads for current-directory
// status, so it also works in old workspaces and with no Work home at all.
func resolveContext(ctx context.Context, target string) (workcontext.Context, error) {
	if err := ctx.Err(); err != nil {
		return workcontext.Context{}, diag.Wrap(diag.Cancelled, err, "status cancelled")
	}
	if target == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return workcontext.Context{}, diag.Wrap(diag.SnapshotUnreadable, err, "cannot determine the current Work directory")
		}
		return workcontext.Current(cwd)
	}
	home, err := workhome.Resolve()
	if err != nil {
		return workcontext.Context{}, diag.Wrap(diag.BootstrapFailed, err, "cannot locate the Work home directory")
	}
	cfg, err := config.Load(home.ConfigFile())
	if err != nil {
		return workcontext.Context{}, err
	}
	c, err := workcontext.ByID(ctx, cfg.Workspace, target, func(ctx context.Context, id string) string { return projection.LookupPathHint(ctx, home.DBFile(), id) })
	if diag.ExitCode(err) != diag.TargetNotFound.Code {
		return c, err
	}
	// Not an id: it may be a path inside a Work. A path that is not keeps the
	// outcome of an unknown id.
	if _, serr := os.Stat(target); serr != nil {
		return c, err
	}
	at, perr := workcontext.Current(target)
	if diag.ExitCode(perr) == diag.TargetNotFound.Code {
		return c, err
	}
	return at, perr
}

// requireActiveContext captures the real directory and identity once. Later
// mutations must reread and compare this expected context under their lock.
func requireActiveContext(ctx context.Context) (workcontext.Context, error) {
	c, err := resolveContext(ctx, "")
	if err != nil {
		return c, err
	}
	if c.State.Work.Status != work.StatusInProgress {
		return workcontext.Context{}, diag.New(diag.TargetArchived, "that Work is archived; enter an active Work to link or import, or use `work status` to inspect this archive").WithHint("Enter an in-progress Work directory before retrying.")
	}
	return c, nil
}

// reloadContextProvider revalidates the selected identity against the latest
// retained registry state. It never substitutes another installed provider.
func reloadContextProvider(home workhome.Home, selected registry.Component) (registry.Component, error) {
	reg, err := adminstate.Revalidate(context.Background(), home, selected)
	if err != nil {
		return registry.Component{}, diag.Wrap(diag.ManualComponentUnavailable, err, "the selected manual component is no longer available")
	}
	for _, c := range reg.Effective().Components {
		if c.QualifiedName() == selected.QualifiedName() && c.Manual != nil {
			return c, nil
		}
	}
	return registry.Component{}, diag.New(diag.ManualComponentUnavailable, "the selected manual component is no longer available")
}

// contextLinkRecorder updates only this Work's derived row/current source.
// A failed optional index never causes a committed snapshot to be reported lost.
func contextLinkRecorder(home workhome.Home, workspace string) func(workcontext.Context, projection.Provenance) error {
	return func(c workcontext.Context, entry projection.Provenance) error {
		db, err := projection.Open(home.DBFile())
		if err != nil {
			return err
		}
		defer db.Close()
		if err := db.Migrate(); err != nil {
			return err
		}
		row := reconcile.SnapshotRow(c.State, indexedWorkDir(workspace, c))
		return db.UpsertWithProvenance(row, []projection.Provenance{entry})
	}
}

// Work mutations use the real path. The index must agree with a scan of the
// configured workspace, but the current Work can belong to an older workspace.
func indexedWorkDir(workspace string, c workcontext.Context) string {
	if workspace == "" {
		return c.WorkDir
	}
	dir := filepath.Join(workspace, c.State.Work.Status, filepath.Base(c.WorkDir))
	candidate, err := os.Lstat(dir)
	if err != nil || !candidate.IsDir() {
		return c.WorkDir
	}
	if actual, err := os.Stat(c.WorkDir); err == nil && os.SameFile(actual, candidate) {
		return dir
	}
	return c.WorkDir
}

// noManualCandidates reports that nothing installed offers the manual role,
// before any selector is opened.
func noManualCandidates(role string) error {
	return diag.Newf(diag.NoEligibleComponent, "no manual %s is available; install or enable a package declaring a manual %s", role, role).WithHint("Inspect installed packages with `work plugin list`.")
}

// linkName is what a Linker links, in the user's words.
func linkName(c registry.Component) string {
	if c.Manual == nil || c.Manual.DisplayName == "" {
		return c.QualifiedName()
	}
	return pluginadmin.SafeText(c.Manual.DisplayName)
}

// manualOptions leads with what can be linked. The Linker's qualified name
// follows, telling apart two plugins that offer the same link.
func manualOptions(choices []extension.Decision) []present.Option[registry.Component] {
	options := make([]present.Option[registry.Component], len(choices))
	for i, d := range choices {
		c := d.Component
		detail := c.QualifiedName()
		if c.Manual.Description != "" {
			// The name leads: a narrow row is truncated from the right.
			detail += " · " + pluginadmin.SafeText(c.Manual.Description)
		}
		options[i] = present.Option[registry.Component]{Value: c, Primary: linkName(c), Secondary: detail}
	}
	return options
}

func reloadSelectedProvider(ctx context.Context, home workhome.Home, selected registry.Component) (*registry.Registry, error) {
	reg, err := adminstate.Revalidate(ctx, home, selected)
	if err != nil {
		return nil, diag.Wrap(diag.ManualComponentUnavailable, err, "the selected manual component changed or is unavailable; select it again")
	}
	return reg, nil
}
