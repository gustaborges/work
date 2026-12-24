package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/reconcile"
	"github.com/gustaborges/work/internal/resume"
	"github.com/gustaborges/work/internal/shellintegration"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/internal/worklist"
)

// newResumeCmd registers `work resume [WORK]`.
func newResumeCmd() *cobra.Command {
	return &cobra.Command{
		Use:           "resume [WORK]",
		Short:         "Resume an existing Work, most recently accessed first",
		Long:          "Resume an existing Work, most recently accessed first.\n\nWORK is a Work id or a path inside a Work.",
		Args:          cobra.MaximumNArgs(1),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			var target string
			if len(args) == 1 {
				target = args[0]
			}
			return runResume(cmd, target, cmd.Flags().Changed("json"))
		},
	}
}

func runResume(cmd *cobra.Command, target string, jsonSet bool) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	out := cmd.OutOrStdout()
	errOut := cmd.ErrOrStderr()
	interactive := present.IsInteractive()
	pio := present.IO{In: cmd.InOrStdin(), UI: errOut}
	target = strings.TrimSpace(target)

	// --json is a read-only flag; resume is a mutation (ADR-0017).
	if jsonSet {
		return diag.New(diag.Usage, "--json is not accepted on `work resume` (it is a mutation)")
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
	workspaceRoot := strings.TrimSpace(cfg.Workspace)

	// With no workspace configured there are no Works: settle the three flows
	// without opening (or rebuilding) a projection database.
	if workspaceRoot == "" {
		return resumeNoWorks(errOut, target, interactive)
	}

	db, report, err := reconcile.Open(workspaceRoot, home.DBFile())
	if err != nil {
		return diag.Wrap(diag.BootstrapFailed, err, "cannot open the lookup index")
	}
	defer db.Close()
	printSkipped(errOut, report)

	// Resolve the Work to resume: an explicit id skips the list entirely.
	var row worklist.WorkRow
	if target != "" {
		rows, err := worklist.List(db, true)
		if err != nil {
			return diag.Wrap(diag.BootstrapFailed, err, "cannot read the lookup index")
		}
		r, outcome := worklist.Resolve(rows, workIDFor(knownWork(rows), target))
		switch outcome {
		case worklist.NotFound:
			return diag.New(diag.TargetNotFound, "no Work has that id").
				WithHint("run `work resume` with no id to pick from the active Works")
		case worklist.Review:
			return reviewNotAccepted("work resume")
		case worklist.Archived:
			return diag.New(diag.TargetArchived, "that Work is archived and cannot be resumed").
				WithHint("run `work resume` with no id to pick from the active Works")
		}
		row = r
	} else {
		rows, err := worklist.List(db, false)
		if err != nil {
			return diag.Wrap(diag.BootstrapFailed, err, "cannot read the lookup index")
		}
		if len(rows) == 0 {
			fmt.Fprintln(errOut, "note: no Works to resume")
			return nil
		}
		if !interactive {
			return diag.New(diag.Usage,
				"pass a Work id to resume; run `work resume` in a terminal to pick from the list")
		}
		worklist.AttachLinks(rows, cfg.ListedLinks())
		links := startListLinks(ctx, errOut, home, cfg, cfg.ListedLinks(), rows)
		defer links.stop()
		opts := make([]present.Option[worklist.WorkRow], len(rows))
		for i, r := range rows {
			opts[i] = present.Option[worklist.WorkRow]{
				ID:        r.ID,
				Value:     r,
				Primary:   r.DisplayName,
				Secondary: r.RelativeTime + " • " + r.Branch,
				Column:    links.column(r.ID),
			}
		}
		row, err = present.Select(ctx, pio, present.SelectSpec[worklist.WorkRow]{
			Title:            "Resume a Work",
			GapBeforeOptions: true,
			Filterable:       true,
			Options:          opts,
			Updates:          links.updates,
			Open:             openLink,
			Receipt:          func(o present.Option[worklist.WorkRow]) string { return o.Value.DisplayName },
		})
		// Nothing may still be writing the Work that is about to be resumed.
		links.stop()
		if err != nil {
			return err
		}
	}

	res, err := resume.Run(ctx, resume.Params{
		Home:         home,
		DB:           db,
		ID:           row.ID,
		SnapshotPath: row.SnapshotPath,
		WorktreePath: row.WorktreePath,
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "work: resumed %s\n", row.ID)
	fmt.Fprintf(out, "work: path %s\n", res.WorktreePath)
	if res.IndexStale {
		fmt.Fprintln(errOut, "note: the lookup index could not be updated; it will self-heal on the next `work` command")
	}

	if shellintegration.Active() {
		if err := shellintegration.WriteTargetPath(res.WorktreePath); err != nil {
			return err
		}
	} else {
		shellintegration.ReportNoIntegration(errOut, res.WorktreePath, shellintegration.DetectShell())
	}
	return nil
}

// reviewNotAccepted is why command refuses a review that was named.
func reviewNotAccepted(command string) error {
	return diag.Newf(diag.Usage, "that Work is a review, which `%s` does not accept", command).
		WithHint("Use `work review resume` to return to it, or `work review remove` to delete it.")
}

// resumeNoWorks handles the three flows when no workspace root is configured and
// therefore no Work can exist.
func resumeNoWorks(errOut io.Writer, target string, interactive bool) error {
	if target != "" {
		return diag.New(diag.TargetNotFound, "no Work has that id").
			WithHint("run `work resume` with no id to pick from the active Works")
	}
	if !interactive {
		return diag.New(diag.Usage,
			"pass a Work id to resume; run `work resume` in a terminal to pick from the list")
	}
	fmt.Fprintln(errOut, "note: no Works to resume")
	return nil
}

// printSkipped surfaces each unreadable snapshot the index rebuild/reconcile
// skipped, so the user learns a Work is missing from the list without the
// command failing (FR-024).
func printSkipped(errOut io.Writer, r reconcile.Report) {
	for _, s := range r.Skipped {
		fmt.Fprintf(errOut, "note: %s: %s: %s\n", diag.SnapshotUnreadable.Token, s.Path, s.Reason)
	}
}
