package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/extension"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/review"
	"github.com/gustaborges/work/internal/starter"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
)

// prospectiveSubject is the review about to be created, as far as deciding what
// could be produced for it goes. Facts only the checkout will settle are stood
// in for, since nothing matches on their values.
func prospectiveSubject(starterComp registry.Component, mode starter.ReviewMode, published starter.Reference) extension.Subject {
	const pending = "pending"
	return extension.Subject{
		State: &work.State{
			Work: work.WorkSection{
				StartMode: work.StartModeReview, Branch: mode.Branch(),
				BaseBranch: mode.TargetBranch, BaseCommit: pending,
			},
			Links: published.Links, Meta: published.Meta,
		},
		WorktreePath: pending,
		Starter:      starterComp,
	}
}

// unavailableItems names the required items nothing installed could produce.
func unavailableItems(reg *registry.Registry, reviewer registry.Component, s extension.Subject) []string {
	var out []string
	for _, item := range reviewer.Requires {
		if len(extension.Providers(reg, reviewer.Provider, item, s)) == 0 {
			out = append(out, item.Name())
		}
	}
	return out
}

// chooseReviewer returns the reviewer to open, or nil when none is installed.
// One is used as it is; several are offered every time.
func chooseReviewer(ctx context.Context, pio present.IO, interactive bool, reg *registry.Registry, s extension.Subject) (*registry.Component, error) {
	reviewers := slices.Clone(reg.Effective().ByRole(registry.RoleReviewer))
	slices.SortFunc(reviewers, func(a, b registry.Component) int {
		return strings.Compare(a.QualifiedName(), b.QualifiedName())
	})
	switch {
	case len(reviewers) == 0:
		return nil, nil
	case len(reviewers) == 1:
		return &reviewers[0], nil
	case !interactive:
		names := make([]string, len(reviewers))
		for i, c := range reviewers {
			names[i] = c.QualifiedName()
		}
		return nil, diag.Newf(diag.ReviewerAmbiguous, "several reviewers are installed (%s); run in an interactive terminal to choose one",
			strings.Join(names, ", "))
	}
	opts := make([]present.Option[registry.Component], len(reviewers))
	for i, c := range reviewers {
		opts[i] = present.Option[registry.Component]{
			Value: c, Primary: pluginadmin.SafeText(c.DisplayName), Secondary: c.QualifiedName(),
		}
		if missing := unavailableItems(reg, c, s); len(missing) > 0 {
			opts[i].Disabled = c.QualifiedName() + " • unavailable: nothing provides " + strings.Join(missing, ", ")
		}
	}
	chosen, err := present.Select(ctx, pio, present.SelectSpec[registry.Component]{
		Title:   "Reviewer",
		Options: opts,
		Receipt: func(o present.Option[registry.Component]) string { return o.Primary },
	})
	if err != nil {
		return nil, err
	}
	return &chosen, nil
}

// reviewSession is a created area and the reviewer about to open in it.
type reviewSession struct {
	home        workhome.Home
	registry    *registry.Registry
	reviewer    registry.Component
	starter     registry.Component
	area        review.Area
	args        []string
	interactive bool
}

// runReviewer produces what the reviewer asked for and hands it the terminal
// until it exits.
func runReviewer(ctx context.Context, cmd *cobra.Command, s reviewSession) error {
	if err := produceContext(ctx, cmd, s); err != nil {
		return err
	}
	failed := func(cause error) error {
		return diag.Wrapf(diag.ReviewerFailed, cause, "the reviewer %s failed: %v", s.reviewer.QualifiedName(), cause)
	}
	var wait func() error
	// The administrative lock covers the start only: plugin administration must
	// not wait for someone to finish reading a pull request.
	err := adminstate.WithInvocation(ctx, s.home, s.reviewer, func() error {
		var err error
		wait, err = ipc.StartInteractive(s.reviewer.Target(s.home.PluginsDir()), s.area.Dir, s.args)
		return err
	})
	if err != nil {
		var typed *diag.Error
		if errors.As(err, &typed) {
			return err
		}
		return failed(err)
	}
	if err := wait(); err != nil {
		return failed(err)
	}
	return nil
}

// produceContext produces each required item, then each optional one. A missing
// required item is an error; a missing optional one only a warning.
func produceContext(ctx context.Context, cmd *cobra.Command, s reviewSession) error {
	if len(s.reviewer.Requires)+len(s.reviewer.Optional) == 0 {
		return nil
	}
	var index extension.Indexer
	if db, err := projection.Open(s.home.DBFile()); err == nil {
		defer db.Close()
		index = db
	}
	errOut := cmd.ErrOrStderr()
	supplier := extension.NewSupplier(extension.Context{
		Home: s.home, Registry: s.registry, State: s.area.State, Starter: s.starter,
		WorktreePath: s.area.Worktree(), WorkDir: s.area.Dir, SnapshotPath: s.area.SnapshotPath(),
		Index: index, Observer: newProgressObserver(errOut, cmd.InOrStdin(), s.interactive),
	})
	for _, item := range s.reviewer.Requires {
		if err := supplier.Produce(ctx, s.reviewer.Provider, item); err != nil {
			var missing *diag.Error
			if errors.As(err, &missing) && missing.Category == diag.ReviewContextMissing {
				return missing.WithHint("The review area was kept; fix the cause and run `work review` again.")
			}
			return err
		}
	}
	for _, item := range s.reviewer.Optional {
		err := supplier.Produce(ctx, s.reviewer.Provider, item)
		if err == nil {
			continue
		}
		var missing *diag.Error
		if !errors.As(err, &missing) || missing.Category != diag.ReviewContextMissing {
			return err
		}
		renderWarning(errOut, cmd.InOrStdin(), s.interactive, diag.NewWarning(missing.Category.Token,
			s.area.State.Work.ID, s.reviewer.QualifiedName(), "review", fmt.Sprintf("optional context: %s", missing.Msg)))
	}
	return nil
}
