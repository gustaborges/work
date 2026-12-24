package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/backlog"
	"github.com/gustaborges/work/internal/bootstrap"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/locator"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/reporef"
	"github.com/gustaborges/work/internal/reporesolve"
	"github.com/gustaborges/work/internal/workhome"
)

// newBacklogCmd registers `work backlog [repository]`.
func newBacklogCmd() *cobra.Command {
	return &cobra.Command{
		Use:           "backlog [repository]",
		Short:         "Browse a repository's backlog and start a Work from an item",
		Args:          cobra.MaximumNArgs(1),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			source := ""
			if len(args) == 1 {
				source = args[0]
			}
			return runBacklog(cmd, source)
		},
	}
}

func runBacklog(cmd *cobra.Command, source string) error {
	if cmd.Flags().Changed("json") {
		return diag.New(diag.Usage, "--json is not accepted on `work backlog`; use `work repository backlog item list`")
	}
	if !present.IsInteractive() {
		return diag.New(diag.Usage, "`work backlog` is interactive; use `work repository backlog view list` and `item list` in automation")
	}
	home, err := workhome.Resolve()
	if err != nil {
		return diag.Wrap(diag.BootstrapFailed, err, "cannot locate the Work home directory")
	}
	if err := mutationPreflight(cmd, home); err != nil {
		return err
	}
	ctx := cmd.Context()
	if err := bootstrap.EnsureSeedContext(ctx, home); err != nil {
		return err
	}
	if err := gitx.Preflight(); err != nil {
		return diag.Wrap(diag.BootstrapFailed, err, "git is required but not usable")
	}
	pio := present.IO{In: cmd.InOrStdin(), UI: cmd.ErrOrStderr()}
	path, err := backlogRepositoryPath(ctx, home, pio, source, true)
	if err != nil {
		return err
	}
	repo, err := backlog.OpenRepository(path)
	if err != nil {
		return err
	}
	url, err := browseBacklog(ctx, cmd, home, pio, repo)
	if err != nil {
		return err
	}
	// The terminal is restored; the ordinary journey owns every creation choice.
	return runStart(cmd, url, startFlags{})
}

// currentRepository is the root of the Git checkout holding the working
// directory, or "".
func currentRepository() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	root, err := gitx.DiscoverRepoRoot(cwd)
	if err != nil {
		return ""
	}
	return root
}

// backlogRepositoryPath selects the clone as `work start` does, without any
// creation choice. An empty source means the current repository. A directory is
// validated directly, so it needs no plugin.
func backlogRepositoryPath(ctx context.Context, home workhome.Home, pio present.IO, source string, interactive bool) (string, error) {
	if source == "" {
		if source = currentRepository(); source == "" {
			if !interactive {
				return "", diag.New(diag.Usage, "pass --repository or run inside a Git repository")
			}
			answers, err := present.Wizard(ctx, pio, present.WizardSpec{Steps: []present.Step{
				present.InputStep("repository", func(present.Answers) (present.InputSpec, error) {
					return present.InputSpec{Title: "Repository (name, path or URL)", Validate: func(_ context.Context, s string) error {
						if strings.TrimSpace(s) == "" {
							return errors.New("a repository is required")
						}
						return nil
					}}, nil
				}),
			}})
			if err != nil {
				return "", err
			}
			source = strings.TrimSpace(answers.String("repository"))
		}
	}
	if info, err := os.Stat(source); err == nil && info.IsDir() {
		return reporef.ValidatePath(source)
	}

	snapshot, err := adminstate.Read(ctx, home)
	if err != nil {
		return "", err
	}
	reg, cfg := snapshot.Registry, snapshot.Config
	res, err := reporesolve.Resolve(ctx, reporesolve.Deps{
		Home: home, Registry: reg,
		Locator: locator.Deps{
			Guard: func(ctx context.Context, c registry.Component, invoke func() error) error {
				return adminstate.WithInvocation(ctx, home, c, invoke)
			},
			PluginsDir: home.PluginsDir(),
			Policy:     cfg.RepositoryResolution.Locators,
			Roots:      cfg.RepositoryRoots,
			Registry:   reg,
		},
		Choose: func(ctx context.Context, colliding []registry.Component) (registry.Component, error) {
			if !interactive {
				return registry.Component{}, diag.Newf(diag.StarterAmbiguous, "%d Starters matched this argument; pass a local path", len(colliding))
			}
			return present.Select(ctx, pio, starterSelectSpec(colliding))
		},
	}, source)
	if err != nil {
		return "", err
	}
	if res.Path != "" {
		return res.Path, nil
	}
	if !interactive {
		return "", diag.Newf(diag.RepositoryAmbiguous, "%d repositories matched this reference", len(res.Candidates)).
			WithHint("Pass the path of one clone.")
	}
	chosen, err := present.Select(ctx, pio, candidateSelectSpec(res.Candidates))
	return chosen.Path, err
}

// itemCode is the compact identifier shown before a title.
func itemCode(id string) string {
	if id != "" && !strings.ContainsFunc(id, func(r rune) bool { return !unicode.IsDigit(r) }) {
		return "#" + id
	}
	return id
}

// unavailableBacklog explains why no view can be opened.
func unavailableBacklog(providers []backlog.Provider, views []backlog.View) error {
	var why []string
	for _, p := range providers {
		if p.Diagnostic != "" {
			why = append(why, p.Label+": "+p.Diagnostic)
		}
	}
	for _, v := range views {
		if v.Invalid != "" {
			why = append(why, v.ID()+": "+v.Invalid)
		}
	}
	msg, hint := "no backlog view applies to this repository", "Check the repository's remotes, or add another provider with `work plugin add`."
	switch {
	case len(providers) == 0:
		msg = "no backlog provider is installed and enabled"
		hint = "Install a plugin with a backlog provider, such as `github@work`, or enable one."
	case len(why) > 0:
		msg = "no backlog view is available: " + strings.Join(why, "; ")
		hint = "Fix the reported problem and retry."
	case len(views) > 0:
		msg = "every backlog view of this repository is hidden"
		hint = "Run `work repository backlog view show <view>` or `work repository backlog reset`."
	}
	return diag.New(diag.BacklogUnavailable, msg).WithHint(hint)
}

// browseBacklog runs discovery and the browser, returning the chosen item's
// start URL.
func browseBacklog(ctx context.Context, cmd *cobra.Command, home workhome.Home, pio present.IO, repo backlog.Repository) (string, error) {
	svc, err := backlog.Open(ctx, home, repo)
	if err != nil {
		return "", err
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "Looking for backlog views…")
	providers, err := svc.Discover(ctx)
	if err != nil {
		return "", err
	}
	printProviderStderr(cmd.ErrOrStderr(), providers)
	all := backlog.EffectiveViews(providers, svc.Record)
	views := backlog.Visible(all)
	if len(views) == 0 {
		return "", unavailableBacklog(providers, all)
	}

	labels := map[string]int{}
	for _, p := range providers {
		labels[p.Label]++
	}
	// Page failures are held back while the browser owns the screen.
	var mu sync.Mutex
	var failures []error
	spec := present.BrowseSpec{
		Title:   "Backlog · " + repo.Context.Name,
		Initial: backlog.Initial(views, svc.Record),
		Load: func(ctx context.Context, i int, search, cursor string) (present.BrowsePage, error) {
			page, err := svc.ListPage(ctx, views[i], backlog.DefaultLimit, cursor, search)
			if err != nil {
				if ctx.Err() == nil {
					mu.Lock()
					failures = append(failures, err)
					mu.Unlock()
				}
				return present.BrowsePage{}, err
			}
			out := present.BrowsePage{Next: page.Next}
			for _, it := range page.Items {
				out.Items = append(out.Items, present.BrowseItem{ID: it.ID, Code: itemCode(it.ID), Title: it.Title, Meta: it.Metadata, Value: it.URL})
			}
			return out, nil
		},
		Opened: func(i int) error {
			return backlog.Remember(ctx, home, repo, views[i].Ref)
		},
	}
	for _, v := range views {
		group := v.Provider.Label
		if labels[group] > 1 {
			group += " (" + v.Ref.Component + ")"
		}
		spec.Views = append(spec.Views, present.BrowseView{Group: group, Label: v.Title, RemoteSearch: v.RemoteSearch})
	}
	for _, p := range providers {
		if p.Diagnostic != "" {
			spec.Notices = append(spec.Notices, p.Label+": "+p.Diagnostic)
		}
	}
	res, err := present.Browse(ctx, pio, spec)
	if os.Getenv("WORK_DEBUG") != "" {
		mu.Lock()
		for _, failure := range failures {
			if cause := errors.Unwrap(failure); cause != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), cause)
			}
		}
		mu.Unlock()
	}
	if err != nil {
		return "", err
	}
	// The provider may have changed while the browser was open.
	if _, err := adminstate.Revalidate(ctx, home, views[res.View].Provider.Component); err != nil {
		return "", err
	}
	return res.Item.Value, nil
}
