package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/resume"
)

func newReviewResumeCmd() *cobra.Command {
	return &cobra.Command{
		Use:           "resume",
		Short:         "Go back to a review, or start it over",
		Args:          noArgsUsage,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE:          runReviewResume,
	}
}

func runReviewResume(cmd *cobra.Command, _ []string) error {
	ctx, errOut := cmd.Context(), cmd.ErrOrStderr()
	list, err := openReviewList(ctx, cmd, "note: no reviews to resume")
	if list == nil {
		return err
	}
	defer list.close()

	spec := list.spec("Resume a Review")
	spec.EnterLabel = "go"
	spec.Alternate = &present.Action{Key: "r", Label: "review"}
	row, startOver, err := present.SelectAction(ctx, present.IO{In: cmd.InOrStdin(), UI: errOut}, spec)
	// Nothing may still be writing the review that is about to be acted on.
	list.links.stop()
	if err != nil {
		return err
	}
	if startOver {
		if row.Link == nil {
			return diag.New(diag.SnapshotUnreadable, "cannot read the review's pull request link")
		}
		return runReview(cmd, row.Link.Value, reviewFlags{})
	}

	res, err := resume.Run(ctx, resume.Params{
		Home: list.home, DB: list.db, ID: row.ID, SnapshotPath: row.SnapshotPath, WorktreePath: row.DirPath,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "work: review %s\nwork: path %s\n", row.ID, row.DirPath)
	if res.IndexStale {
		fmt.Fprintln(errOut, "note: the lookup index could not be updated; it will self-heal on the next `work` command")
	}
	return moveShell(errOut, row.DirPath)
}
