package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/linkrefresh"
	"github.com/gustaborges/work/internal/lockfile"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/reconcile"
	"github.com/gustaborges/work/internal/review"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
)

func newReviewPruneCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "prune",
		Short: "Delete the reviews of merged and closed pull requests",
		Long: "Delete the reviews of merged and closed pull requests.\n\n" +
			"Each pull request's status is checked first. Whatever was written in a deleted area is lost.",
		Args:          noArgsUsage,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE:          runReviewPrune,
	}
}

func runReviewPrune(cmd *cobra.Command, _ []string) error {
	if cmd.Flags().Changed("json") {
		return diag.Newf(diag.Usage, "--json is not accepted on `%s`", cmd.CommandPath())
	}
	home, err := workhome.Resolve()
	if err != nil {
		return diag.Wrap(diag.BootstrapFailed, err, "cannot locate the Work home directory")
	}
	if err := gitx.Preflight(); err != nil {
		return diag.Wrap(diag.BootstrapFailed, err, "git is required but not usable")
	}
	cfg, err := config.Load(home.ConfigFile())
	if err != nil {
		return err
	}
	out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
	workspaceRoot := strings.TrimSpace(cfg.Workspace)
	if workspaceRoot == "" {
		fmt.Fprintln(out, "work: nothing to prune")
		return nil
	}
	db, report, err := reconcile.Open(workspaceRoot, home.DBFile())
	if err != nil {
		return diag.Wrap(diag.BootstrapFailed, err, "cannot open the lookup index")
	}
	_ = db.Close()
	printSkipped(errOut, report)

	failed, err := checkReviewStatuses(cmd, home, workspaceRoot)
	if err != nil {
		return err
	}
	removed, skipped, err := review.Prune(cmd.Context(), home, workspaceRoot)
	for _, a := range removed {
		fmt.Fprintln(out, removedLine(a))
	}
	for _, s := range skipped {
		fmt.Fprintf(errOut, "note: review %s (%s) was not removed: %s\n",
			s.Area.State.Work.ID, pluginadmin.SafeText(s.Area.RepoName()), s.Reason)
	}
	if err != nil {
		return err
	}
	if len(removed)+len(skipped) == 0 {
		fmt.Fprintln(out, "work: nothing to prune")
	}
	if failed {
		return diag.New(diag.RefreshFailed, "some pull requests could not be checked; their saved status was used")
	}
	return nil
}

// checkReviewStatuses asks for the status of every pull request not known to be
// finished, however recently it was checked. It reports whether a check failed.
func checkReviewStatuses(cmd *cobra.Command, home workhome.Home, workspaceRoot string) (failed bool, err error) {
	areas, err := review.List(workspaceRoot)
	if err != nil || len(areas) == 0 {
		return false, err
	}
	// Loading the registry starts nothing and only reviews need it.
	_, _, reg, err := loadContextGlobals()
	if err != nil {
		return false, err
	}
	errOut := cmd.ErrOrStderr()
	var works []workcontext.Context
	var targets []refreshTarget
	for _, a := range areas {
		c, err := workcontext.Read(a.Dir)
		if err != nil {
			return false, err
		}
		works = append(works, c)
		targets = append(targets, refreshTarget{context: c, repo: a.RepoName()})
	}
	plan := linkrefresh.NewPlan(linkrefresh.Params{
		Registry: reg, Works: works, Due: &linkrefresh.Due{Keys: []string{work.ReviewLinkKey}},
	})
	if len(plan.Checks) == 0 {
		return false, nil
	}
	interactive := present.IsInteractive()
	progress := newProgressObserver(errOut, cmd.InOrStdin(), interactive)
	result, err := linkrefresh.Run(cmd.Context(), plan, linkrefresh.Options{
		Home:     home,
		LockWait: lockfile.DefaultTimeout,
		Record:   func(c workcontext.Context, p projection.Provenance) error { return recordContextLink(home, c, p) },
		Running: func(component string) {
			progress.line(fmt.Sprintf("work: running %s (%s)", component, linkrefresh.Operation))
		},
		Warn: func(w diag.Warning) {
			if interactive {
				w = namingWork(w, targets)
			}
			renderWarning(errOut, cmd.InOrStdin(), interactive, w)
		},
		Debug: func(note string) {
			if os.Getenv("WORK_DEBUG") != "" {
				fmt.Fprintln(errOut, "debug: "+note)
			}
		},
	})
	if err != nil {
		return false, err
	}
	return result.Failed, nil
}
