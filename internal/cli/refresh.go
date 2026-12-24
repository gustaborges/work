package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/linkrefresh"
	"github.com/gustaborges/work/internal/lockfile"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/reconcile"
	"github.com/gustaborges/work/internal/reltime"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/internal/worklist"
)

// refreshTarget is one Work to refresh with the name it is reported under.
type refreshTarget struct {
	context workcontext.Context
	repo    string
}

func newRefreshCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "refresh [WORK]...",
		Short:         "Find and update the pull requests and other links of your Works",
		Long:          "Ask the installed Linkers to find missing links and describe saved ones.\n\nWithout arguments every active Work is checked. Each WORK is a Work id or a path inside a Work.",
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE:          runRefresh,
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return diag.Wrap(diag.Usage, err, err.Error()) })
	return cmd
}

func runRefresh(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	if cmd.Flags().Changed("json") {
		return diag.New(diag.Usage, "--json is not accepted on `work refresh` (it is a mutation)")
	}
	home, cfg, reg, err := loadContextGlobals()
	if err != nil {
		return err
	}
	out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()

	var targets []refreshTarget
	if len(args) == 0 {
		targets, err = activeTargets(errOut, home, cfg)
	} else {
		targets, err = namedTargets(ctx, home, cfg, args)
	}
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		fmt.Fprintln(out, "work: nothing to refresh: there are no active Works")
		return nil
	}

	works := make([]workcontext.Context, len(targets))
	for i, t := range targets {
		works[i] = t.context
	}
	plan := linkrefresh.NewPlan(linkrefresh.Params{Registry: reg, Works: works})
	if len(plan.Checks) == 0 {
		fmt.Fprintln(out, "work: nothing to refresh: no installed Linker supports these Works")
		return nil
	}

	progress := newProgressObserver(errOut, cmd.InOrStdin(), present.IsInteractive())
	debug := os.Getenv("WORK_DEBUG") != ""
	var results []linkrefresh.Result
	report, err := linkrefresh.Run(ctx, plan, linkrefresh.Options{
		Home:     home,
		LockWait: lockfile.DefaultTimeout,
		Record:   func(c workcontext.Context, p projection.Provenance) error { return recordContextLink(home, c, p) },
		Running: func(component string) {
			progress.line(fmt.Sprintf("work: running %s (%s)", component, linkrefresh.Operation))
		},
		Done: func(r linkrefresh.Result) { results = append(results, r) },
		Warn: func(w diag.Warning) {
			interactive := present.IsInteractive()
			if interactive {
				w = namingWork(w, targets)
			}
			renderWarning(errOut, cmd.InOrStdin(), interactive, w)
		},
		Debug: func(note string) {
			if debug {
				fmt.Fprintln(errOut, "debug: "+note)
			}
		},
	})
	if err != nil {
		return err
	}
	writeRefreshReport(out, targets, plan, results, time.Now())
	if report.Failed {
		return diag.New(diag.RefreshFailed, "some links could not be checked; their saved values were kept")
	}
	return nil
}

// namingWork adds the Work's report name to a warning's summary. The
// interactive warning line has no Work of its own, and one refresh covers many.
func namingWork(w diag.Warning, targets []refreshTarget) diag.Warning {
	for _, t := range targets {
		if s := t.context.State.Work; s.ID == w.Work {
			w.Summary = statusText(t.repo+"  "+cmp.Or(s.Slug, s.Branch)) + ": " + w.Summary
			break
		}
	}
	return w
}

// activeTargets lists every active Work and review, most recently opened first.
// A Work whose snapshot cannot be read is noted and left out.
func activeTargets(errOut io.Writer, home workhome.Home, cfg *config.Config) ([]refreshTarget, error) {
	workspace := strings.TrimSpace(cfg.Workspace)
	if workspace == "" {
		return nil, nil
	}
	db, report, err := reconcile.Open(workspace, home.DBFile())
	if err != nil {
		return nil, diag.Wrap(diag.BootstrapFailed, err, "cannot open the lookup index")
	}
	defer db.Close()
	printSkipped(errOut, report)
	rows, err := worklist.List(db, false)
	if err != nil {
		return nil, diag.Wrap(diag.BootstrapFailed, err, "cannot read the lookup index")
	}
	reviews, err := worklist.ListReviews(db)
	if err != nil {
		return nil, diag.Wrap(diag.BootstrapFailed, err, "cannot read the lookup index")
	}
	rows = append(rows, reviews...)
	slices.SortStableFunc(rows, func(a, b worklist.WorkRow) int {
		return cmp.Or(b.LastAccessedAt.Compare(a.LastAccessedAt), cmp.Compare(b.ID, a.ID))
	})
	var out []refreshTarget
	for _, row := range rows {
		c, err := workcontext.Read(row.DirPath)
		if err != nil {
			fmt.Fprintf(errOut, "note: %s: %s: skipped\n", diag.SnapshotUnreadable.Token, row.SnapshotPath)
			continue
		}
		if c.State.Work.Status == work.StatusInProgress {
			out = append(out, refreshTarget{context: c, repo: row.RepoName})
		}
	}
	return out, nil
}

// namedTargets resolves every argument before anything is refreshed, counting a
// Work named twice once.
func namedTargets(ctx context.Context, home workhome.Home, cfg *config.Config, args []string) ([]refreshTarget, error) {
	const hint = "Run `work refresh` with no arguments to check every active Work."
	seen := map[string]bool{}
	var out []refreshTarget
	for _, arg := range args {
		c, err := resolveTarget(ctx, home, cfg.Workspace, arg)
		switch {
		case errors.Is(err, errNoSuchTarget):
			return nil, diag.New(diag.TargetNotFound, errNoSuchTarget.Error()).WithHint(hint)
		case errors.Is(err, errOutsideWork):
			return nil, diag.Newf(diag.TargetNotFound, "%s is not inside a Work", statusText(arg)).WithHint(hint)
		case diag.ExitCode(err) == diag.SnapshotUnreadable.Code:
			return nil, diag.Wrapf(diag.SnapshotUnreadable, err, "cannot read a valid canonical Work snapshot for %s", statusText(arg))
		case err != nil:
			return nil, err
		case c.State.Work.Status != work.StatusInProgress:
			return nil, diag.New(diag.TargetArchived, "that Work is archived")
		}
		if !seen[c.State.Work.ID] {
			seen[c.State.Work.ID] = true
			out = append(out, refreshTarget{context: c, repo: reconcile.SnapshotRow(c.State, c.WorkDir).RepoName})
		}
	}
	// The same order as the lists: last opened first, the id breaking ties.
	slices.SortStableFunc(out, func(a, b refreshTarget) int {
		x, y := a.context.State.Work, b.context.State.Work
		return cmp.Or(cmp.Compare(y.LastAccessedAt, x.LastAccessedAt), cmp.Compare(y.ID, x.ID))
	})
	return out, nil
}

// reportRow is one line of the refresh report: a link of a Work, or a Work
// without one.
type reportRow struct {
	repo, name, label, status, note string
	// url replaces label and status for a link nobody described.
	url string
}

// writeRefreshReport prints one line per saved link of each Work and the
// summary of what changed.
func writeRefreshReport(out io.Writer, targets []refreshTarget, plan linkrefresh.Plan, results []linkrefresh.Result, now time.Time) {
	byWork := map[string]map[string]linkrefresh.Result{}
	for _, r := range results {
		if byWork[r.WorkID] == nil {
			byWork[r.WorkID] = map[string]linkrefresh.Result{}
		}
		byWork[r.WorkID][r.Key] = r
	}
	checked := map[string]bool{}
	for _, c := range plan.Checks {
		checked[c.Work.State.Work.ID] = true
	}

	var rows []reportRow
	var added, changed, failed int
	for _, t := range targets {
		state := t.context.State
		id := state.Work.ID
		name := cmp.Or(state.Work.Slug, state.Work.Branch)
		links := map[string]linkrefresh.State{}
		for key, value := range state.Links {
			links[key] = linkrefresh.State{Value: value, Details: state.LinkDetails[key]}
		}
		notes := map[string]string{}
		archived := false
		for key, r := range byWork[id] {
			if r.Archived {
				archived = true
				break
			}
			if r.After.Value != "" || r.Failed {
				links[key] = r.After
			} else {
				delete(links, key)
			}
			switch {
			case r.Failed:
				failed++
				notes[key] = "not checked"
				// An empty discovery is a check too, but it saw no link.
				if at, ok := r.Before.Details.CheckedTime(); ok && r.Before.Value != "" {
					notes[key] += ", last seen " + reltime.Format(now.Sub(at))
				}
			case r.Before.Value == "" && r.After.Value != "":
				added++
				notes[key] = "new"
			case r.Before.Value != r.After.Value:
				changed++
				notes[key] = "was " + strings.TrimSpace(cmp.Or(r.Before.Details.Label, r.Before.Value)+" "+statusWord(r.Before))
			case statusWord(r.Before) != "" && statusWord(r.Before) != statusWord(r.After):
				changed++
				notes[key] = "was " + statusWord(r.Before)
			}
		}
		if archived {
			continue
		}
		if len(links) == 0 {
			rows = append(rows, reportRow{repo: t.repo, name: name, label: "-"})
			continue
		}
		for _, key := range slices.Sorted(maps.Keys(links)) {
			link := links[key]
			row := reportRow{repo: t.repo, name: name, note: notes[key], label: link.Details.Label, status: statusWord(link)}
			switch {
			case link.Value == "":
				row.label = "-"
			case row.label == "" && row.status == "":
				row.url = link.Value
			}
			rows = append(rows, row)
		}
	}
	writeRows(out, rows)

	var parts []string
	for _, p := range []struct {
		n    int
		what string
	}{{added, "new"}, {changed, "changed"}, {failed, "failed"}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.what))
		}
	}
	if len(parts) == 0 {
		parts = []string{"no changes"}
	}
	noun := "Works"
	if len(checked) == 1 {
		noun = "Work"
	}
	fmt.Fprintf(out, "work: checked %d %s: %s\n", len(checked), noun, strings.Join(parts, ", "))
}

func statusWord(s linkrefresh.State) string {
	if s.Details.Status == nil {
		return ""
	}
	return s.Details.Status.Text
}

// writeRows aligns the report in columns. A URL spans the label and status
// columns without widening them.
func writeRows(out io.Writer, rows []reportRow) {
	var repo, name, label, status int
	for i := range rows {
		r := &rows[i]
		r.repo, r.name, r.url = statusText(r.repo), statusText(r.name), statusText(r.url)
		r.note = statusText(r.note)
		repo, name = max(repo, lipgloss.Width(r.repo)), max(name, lipgloss.Width(r.name))
		label, status = max(label, lipgloss.Width(r.label)), max(status, lipgloss.Width(r.status))
	}
	pad := func(s string, width int) string { return s + strings.Repeat(" ", max(0, width-lipgloss.Width(s))) }
	for _, r := range rows {
		cells := []string{pad(r.repo, repo), pad(r.name, name)}
		if r.url != "" {
			cells = append(cells, r.url)
		} else {
			cells = append(cells, pad(r.label, label), pad(r.status, status))
		}
		cells = append(cells, r.note)
		fmt.Fprintln(out, "  "+strings.TrimRight(strings.Join(cells, "  "), " "))
	}
}
