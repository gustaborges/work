package cli

import (
	"cmp"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/review"
	"github.com/gustaborges/work/internal/work"
)

func newReviewRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:           "remove",
		Short:         "Delete a review area",
		Args:          noArgsUsage,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE:          runReviewRemove,
	}
}

func runReviewRemove(cmd *cobra.Command, _ []string) error {
	ctx, errOut := cmd.Context(), cmd.ErrOrStderr()
	pio := present.IO{In: cmd.InOrStdin(), UI: errOut}
	list, err := openReviewList(ctx, cmd, "note: no reviews to remove")
	if list == nil {
		return err
	}
	defer list.close()

	row, err := present.Select(ctx, pio, list.spec("Remove a Review"))
	list.links.stop()
	if err != nil {
		return err
	}
	area, err := review.Load(row.DirPath)
	if err != nil {
		return diag.Wrap(diag.SnapshotUnreadable, err, "cannot read the review's snapshot")
	}
	unlock, err := review.Lock(ctx, list.home, list.workspace, area.Link())
	if err != nil {
		return err
	}
	defer unlock()

	accepted, err := present.Confirm(ctx, pio, present.ConfirmSpec{
		Title: "Remove the review",
		Impact: fmt.Sprintf("  directory: %s\n  Its code, folder and record are deleted. Nothing is archived.",
			pluginadmin.SafeText(area.Dir)),
		Accept: "Remove", Reject: "Cancel", DefaultReject: true,
	})
	if err != nil {
		return err
	}
	if !accepted {
		return diag.New(diag.Cancelled, "removal declined at the confirmation prompt")
	}

	inside := review.HoldsCurrentDir(area.Dir)
	line := removedLine(area)
	if err := review.Remove(ctx, list.home, list.workspace, area); err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), line)
	if inside {
		return moveShell(errOut, list.workspace)
	}
	return nil
}

// removedLine reports a deleted review by its repository and the pull
// request's label, the branch standing in for one nobody gave.
func removedLine(area review.Area) string {
	label := cmp.Or(area.State.LinkDetails[work.ReviewLinkKey].Label, area.State.Work.Branch)
	return fmt.Sprintf("work: removed review %s  (%s %s)", area.State.Work.ID,
		pluginadmin.SafeText(area.RepoName()), pluginadmin.SafeText(label))
}
