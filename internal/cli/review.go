package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/locator"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/reporesolve"
	"github.com/gustaborges/work/internal/review"
	"github.com/gustaborges/work/internal/shellintegration"
	"github.com/gustaborges/work/internal/starter"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
)

type reviewFlags struct {
	// yes confirms rebuilding an existing review.
	yes bool
	// reviewerArgs are passed to the reviewer unchanged.
	reviewerArgs []string
}

// newReviewCmd registers `work review <link> [-- ARGS...]`.
func newReviewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "review <link> [--yes] [-- ARGS...]",
		Short: "Review a pull request in a disposable area",
		Long: "Review a pull request in a disposable area.\n\n" +
			"The pull request's code is checked out on its own, the context the reviewer asks for is imported " +
			"and the reviewer opens there. Running it again rebuilds the area from the current code.\n\n" +
			"ARGS after -- are passed to the reviewer unchanged.",
		Args:          reviewArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("json") {
				return diag.New(diag.Usage, "--json is not accepted on `work review` (it is a mutation)")
			}
			if len(args) == 0 {
				return cmd.Help()
			}
			var f reviewFlags
			f.yes, _ = cmd.Flags().GetBool("yes")
			f.reviewerArgs = args[1:]
			return runReview(cmd, args[0], f)
		},
	}
	cmd.Flags().Bool("yes", false, "rebuild an existing review without asking")
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return diag.Wrap(diag.Usage, err, err.Error()) })
	cmd.AddCommand(newReviewResumeCmd(), newReviewRemoveCmd(), newReviewPruneCmd())
	return cmd
}

// reviewArgs takes at most one link, followed by the reviewer's own arguments
// after "--".
func reviewArgs(cmd *cobra.Command, args []string) error {
	own := len(args)
	if dash := cmd.ArgsLenAtDash(); dash >= 0 {
		own = dash
	}
	if own > 1 || (own == 0 && len(args) > 0) {
		return diag.New(diag.Usage, "use `work review <link> [--yes] [-- ARGS...]`")
	}
	return nil
}

func runReview(cmd *cobra.Command, link string, f reviewFlags) error {
	out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
	interactive := present.IsInteractive()
	pio := present.IO{In: cmd.InOrStdin(), UI: errOut}

	home, err := workhome.Resolve()
	if err != nil {
		return diag.Wrap(diag.BootstrapFailed, err, "cannot locate the Work home directory")
	}
	// A run that cannot ask for the workspace fails before anything changes.
	if !interactive {
		cfg, err := config.Load(home.ConfigFile())
		if err != nil || strings.TrimSpace(cfg.Workspace) == "" {
			return diag.New(diag.Usage, "no workspace root is configured yet").
				WithHint("Run `work review` once in an interactive terminal.")
		}
	}
	snapshot, err := prepareEnvironment(cmd, home)
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	cfg, reg := snapshot.Config, snapshot.Registry
	if interactive {
		if err := runFirstRunSetup(ctx, pio, home, cfg, "work review", false); err != nil {
			return err
		}
	}
	workspaceRoot := cfg.Workspace

	// The components whose answers the area is built from, checked again before
	// anything is written.
	var used []registry.Component
	deps := reporesolve.Deps{
		Home: home, Registry: reg,
		Locator: locator.Deps{
			Guard: func(ctx context.Context, c registry.Component, invoke func() error) error {
				err := adminstate.WithInvocation(ctx, home, c, invoke)
				if err == nil {
					used = append(used, c)
				}
				return err
			},
			PluginsDir: home.PluginsDir(),
			Policy:     cfg.RepositoryResolution.Locators,
			Roots:      cfg.RepositoryRoots,
			Registry:   reg,
		},
		Choose: func(ctx context.Context, colliding []registry.Component) (registry.Component, error) {
			if !interactive {
				return registry.Component{}, diag.Newf(diag.StarterAmbiguous, "%d Starters matched this argument", len(colliding)).
					WithSummary("More than one Starter matched this argument.").
					WithHint("Pick one interactively, or narrow the argument so only one Starter's pattern matches.")
			}
			return present.Select(ctx, pio, starterSelectSpec(colliding))
		},
	}

	resolved, err := reporesolve.Reference(ctx, deps, strings.TrimSpace(link))
	if err != nil {
		return err
	}
	starterComp := resolved.Starter
	used = append(used, starterComp)
	mode, err := starter.ValidateReview(resolved.Reference)
	if err != nil {
		return err
	}
	published := starter.Bind(starter.MergeMode(resolved.Reference, work.StartModeReview), starterComp, reg)
	prLink := published.Links[work.ReviewLinkKey]

	unlock, err := review.Lock(ctx, home, workspaceRoot, prLink)
	if err != nil {
		return err
	}
	defer unlock()
	existing, found, err := review.Find(workspaceRoot, prLink)
	if err != nil {
		return err
	}
	if found && !f.yes {
		if err := confirmRebuild(ctx, pio, interactive, existing); err != nil {
			return err
		}
	}

	reviewer, err := chooseReviewer(ctx, pio, interactive, reg, prospectiveSubject(starterComp, mode, published))
	if err != nil {
		return err
	}
	if reviewer != nil {
		used = append(used, *reviewer)
	}

	located, err := reporesolve.Locate(ctx, deps, starter.Reference{
		Path: mode.Repository.Path, GitFetchURLs: mode.Repository.GitFetchURLs,
		Name: mode.Repository.Name, Query: mode.Repository.Query,
	})
	if err != nil {
		return err
	}
	repoPath := located.Path
	if repoPath == "" {
		if !interactive {
			return diag.Newf(diag.RepositoryAmbiguous, "%d repositories matched this reference", len(located.Candidates)).
				WithSummary("More than one local clone holds the pull request's repository.").
				WithHint("Adjust repository_roots, or run in an interactive terminal to choose.")
		}
		chosen, err := present.Select(ctx, pio, candidateSelectSpec(located.Candidates))
		if err != nil {
			return err
		}
		repoPath = chosen.Path
	}

	fmt.Fprintln(errOut, "work: fetching the pull request")
	commits, releaseRefs, err := review.Fetch(ctx, gitx.Open(repoPath), review.Key(workspaceRoot, prLink), review.Source{
		URLs: mode.Repository.GitFetchURLs, HeadRef: mode.HeadRef, TargetBranch: mode.TargetBranch,
	})
	if err != nil {
		return err
	}
	defer releaseRefs()

	latest, err := adminstate.Read(ctx, home)
	if err != nil {
		return err
	}
	for _, c := range used {
		if err := adminstate.CheckComponent(latest.Registry, c); err != nil {
			return err
		}
	}
	spec := review.Spec{
		Home: home, Workspace: workspaceRoot, SourceRepo: repoPath, Name: mode.Name,
		Starter: starterLogicalName(reg, starterComp), StarterComponent: starterComp.QualifiedName(),
		Branch: mode.Branch(), TargetBranch: mode.TargetBranch, Commits: commits,
		Links: published.Links, Meta: published.Meta,
	}
	var area review.Area
	if found {
		area, err = review.Rebuild(ctx, existing, spec)
	} else {
		area, err = review.Create(ctx, spec)
	}
	if err != nil {
		return err
	}
	// The worktree now keeps the commits alive.
	releaseRefs()

	fmt.Fprintf(out, "work: review %s\nwork: path %s\n", area.State.Work.ID, area.Dir)
	if reviewer == nil {
		fmt.Fprintln(errOut, "note: no reviewer is installed")
		return moveShell(errOut, area.Dir)
	}
	err = runReviewer(ctx, cmd, reviewSession{
		home: home, registry: latest.Registry, reviewer: *reviewer, starter: starterComp,
		area: area, args: f.reviewerArgs, interactive: interactive,
	})
	// The terminal ends in the area whether or not the reviewer did well.
	if moveErr := moveShell(errOut, area.Dir); err == nil {
		err = moveErr
	}
	return err
}

// confirmRebuild asks before an existing area is emptied.
func confirmRebuild(ctx context.Context, pio present.IO, interactive bool, existing review.Area) error {
	if !interactive {
		return diag.New(diag.Usage, "this pull request already has a review area; pass --yes to rebuild it, discarding everything in it")
	}
	accepted, err := present.Confirm(ctx, pio, present.ConfirmSpec{
		Title: "Rebuild the review",
		Impact: fmt.Sprintf("  directory: %s\n  Everything written in it is deleted and the pull request is fetched again.",
			pluginadmin.SafeText(existing.Dir)),
		Accept: "Rebuild", Reject: "Cancel", DefaultReject: true,
	})
	if err != nil {
		return err
	}
	if !accepted {
		return diag.New(diag.Cancelled, "rebuild declined at the confirmation prompt")
	}
	return nil
}

// moveShell hands dir to the shell, or says where to go when it cannot.
func moveShell(errOut io.Writer, dir string) error {
	if shellintegration.Active() {
		return shellintegration.WriteTargetPath(dir)
	}
	shellintegration.ReportFolderNotMoved(errOut, dir, shellintegration.DetectShell())
	return nil
}
