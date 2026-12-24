package review

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/internal/workspace"
)

// HoldsCurrentDir reports whether the process's working directory is dir or
// inside it.
func HoldsCurrentDir(dir string) bool {
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(workspace.Canonical(dir), workspace.Canonical(cwd))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Remove deletes a review area: its worktree, folder and index row. It accepts
// only a real directory directly under <workspace>/reviews whose snapshot is a
// review with a's identity, and never touches anything outside it, nor any
// branch or the clone's checkout. A clone that no longer exists does not stop
// it. When the process is inside the folder it moves to the workspace root. The
// caller holds the review lock.
func Remove(ctx context.Context, h workhome.Home, workspaceRoot string, a Area) error {
	refuse := func(err error) error {
		return diag.Wrap(diag.SnapshotUnreadable, err, "refusing to delete a folder that is not this review")
	}
	if filepath.Dir(filepath.Clean(a.Dir)) != filepath.Clean(Root(workspaceRoot)) {
		return refuse(nil)
	}
	release, err := lockWork(ctx, h, a.State.Work.ID)
	if err != nil {
		return err
	}
	defer release()
	current, err := Load(a.Dir)
	if err != nil {
		return refuse(err)
	}
	if current.State.Work.ID != a.State.Work.ID {
		return refuse(nil)
	}

	if HoldsCurrentDir(a.Dir) {
		if err := os.Chdir(workspaceRoot); err != nil {
			return materializationFailed(err, "cannot leave the review directory")
		}
	}
	removeWorktree(a.Worktree())
	// The snapshot goes last, so an interrupted removal stays listed.
	err = emptyExceptSnapshot(a.Dir)
	if err == nil {
		err = os.RemoveAll(a.Dir)
	}
	if err != nil {
		return materializationFailed(err, "cannot delete the review directory").WithHint("Run the removal again.")
	}
	// A row left behind is dropped by the next reconciliation.
	if db, err := projection.Open(h.DBFile()); err == nil {
		defer db.Close()
		_ = db.Delete(a.State.Work.ID)
	}
	return nil
}

// removeWorktree unregisters the worktree from its source repository when that
// is reachable. A link in its place is left for the folder's deletion, which
// removes the link and not its target.
func removeWorktree(dir string) {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return
	}
	common, err := gitx.Open(dir).CommonDir()
	if err != nil {
		return
	}
	// Git refuses a path it does not have registered as a linked worktree.
	_ = gitx.Open(common).WorktreeRemove(dir)
}

func emptyExceptSnapshot(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == snapshotName {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
