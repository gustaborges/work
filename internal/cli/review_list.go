package cli

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/reconcile"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/internal/worklist"
)

// reviewList is the saved state behind the resume and remove lists. Both open
// from it without waiting for the network or a plugin.
type reviewList struct {
	home      workhome.Home
	workspace string
	db        *projection.DB
	rows      []worklist.WorkRow
	links     *listLinks
}

// openReviewList loads the reviews and starts refreshing their status. It
// returns nil, having said so, when there are none. The caller must close it.
func openReviewList(ctx context.Context, cmd *cobra.Command, emptyNote string) (*reviewList, error) {
	if cmd.Flags().Changed("json") {
		return nil, diag.Newf(diag.Usage, "--json is not accepted on `%s`", cmd.CommandPath())
	}
	if !present.IsInteractive() {
		return nil, diag.Newf(diag.Usage, "`%s` needs an interactive terminal", cmd.CommandPath())
	}
	errOut := cmd.ErrOrStderr()
	home, err := workhome.Resolve()
	if err != nil {
		return nil, diag.Wrap(diag.BootstrapFailed, err, "cannot locate the Work home directory")
	}
	if err := gitx.Preflight(); err != nil {
		return nil, diag.Wrap(diag.BootstrapFailed, err, "git is required but not usable")
	}
	cfg, err := config.Load(home.ConfigFile())
	if err != nil {
		return nil, err
	}
	l := &reviewList{home: home, workspace: strings.TrimSpace(cfg.Workspace), links: &listLinks{}}
	if l.workspace == "" {
		fmt.Fprintln(errOut, emptyNote)
		return nil, nil
	}
	db, report, err := reconcile.Open(l.workspace, home.DBFile())
	if err != nil {
		return nil, diag.Wrap(diag.BootstrapFailed, err, "cannot open the lookup index")
	}
	l.db = db
	printSkipped(errOut, report)
	if l.rows, err = worklist.ListReviews(db); err != nil {
		l.close()
		return nil, diag.Wrap(diag.BootstrapFailed, err, "cannot read the lookup index")
	}
	if len(l.rows) == 0 {
		l.close()
		fmt.Fprintln(errOut, emptyNote)
		return nil, nil
	}
	keys := []string{work.ReviewLinkKey}
	worklist.AttachLinks(l.rows, keys)
	l.links = startListLinks(ctx, errOut, home, cfg, keys, l.rows)
	return l, nil
}

func (l *reviewList) close() {
	l.links.stop()
	_ = l.db.Close()
}

// spec is the list's selector: repository and title, then author, branch and
// last access, with the pull request's number and status beside them.
func (l *reviewList) spec(title string) present.SelectSpec[worklist.WorkRow] {
	names := map[string]int{}
	for _, r := range l.rows {
		names[reviewName(r)]++
	}
	opts := make([]present.Option[worklist.WorkRow], len(l.rows))
	for i, r := range l.rows {
		name := reviewName(r)
		if names[name] > 1 && len(r.ID) >= 6 {
			name += "  (" + r.ID[:6] + ")"
		}
		detail := []string{}
		if r.Author != "" {
			detail = append(detail, pluginadmin.SafeText(r.Author))
		}
		detail = append(detail, pluginadmin.SafeText(r.Branch), r.RelativeTime)
		opts[i] = present.Option[worklist.WorkRow]{
			ID: r.ID, Value: r, Primary: name, Secondary: strings.Join(detail, " • "), Column: l.links.column(r.ID),
		}
	}
	return present.SelectSpec[worklist.WorkRow]{
		Title:            title,
		GapBeforeOptions: true,
		Filterable:       true,
		Options:          opts,
		Updates:          l.links.updates,
		Open:             openLink,
		Receipt:          func(o present.Option[worklist.WorkRow]) string { return o.Primary },
	}
}

// reviewName is a review's repository and title, the branch standing in for a
// title nobody gave.
func reviewName(r worklist.WorkRow) string {
	return r.RepoName + "  " + pluginadmin.SafeText(cmp.Or(r.Title, r.Branch))
}
