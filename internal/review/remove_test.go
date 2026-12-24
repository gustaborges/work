package review

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gustaborges/work/internal/gittest"
)

func (b bench) remove(a Area) error {
	return Remove(context.Background(), b.spec.Home, b.spec.Workspace, a)
}

func TestRemoveDeletesModifiedAreaAndLeavesTheCloneAlone(t *testing.T) {
	b := newBench(t)
	before := b.cloneState(t)
	a := b.create(t)
	gittest.Git(t, a.Worktree(), "commit", "-q", "--allow-empty", "-m", "local")
	os.WriteFile(filepath.Join(a.Worktree(), ".gitignore"), []byte("ignored\n"), 0o644)
	os.WriteFile(filepath.Join(a.Worktree(), "ignored"), []byte("x"), 0o644)
	t.Chdir(a.Worktree())

	if err := b.remove(a); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(a.Dir); !os.IsNotExist(err) {
		t.Errorf("folder survived: %v", err)
	}
	cwd, _ := os.Getwd()
	if real, _ := filepath.EvalSymlinks(b.spec.Workspace); cwd != real && cwd != b.spec.Workspace {
		t.Errorf("cwd = %s, want the workspace root", cwd)
	}
	if rows := b.rows(t); len(rows) != 0 {
		t.Errorf("rows = %+v", rows)
	}
	if worktrees := gittest.Git(t, b.clone, "worktree", "list"); strings.Count(worktrees, "\n") != 0 {
		t.Errorf("worktree registration left: %s", worktrees)
	}
	if after := b.cloneState(t); after != before {
		t.Errorf("clone changed:\n%s\nwas\n%s", after, before)
	}
}

func TestRemoveWithoutItsClone(t *testing.T) {
	b := newBench(t)
	a := b.create(t)
	if err := os.RemoveAll(b.clone); err != nil {
		t.Fatal(err)
	}
	if err := b.remove(a); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(a.Dir); !os.IsNotExist(err) {
		t.Errorf("folder survived: %v", err)
	}
}

func TestRemoveDoesNotFollowLinks(t *testing.T) {
	b := newBench(t)
	a := b.create(t)

	// A link inside the area, in place of the worktree, to someone's work.
	other := filepath.Join(t.TempDir(), "other")
	gittest.Git(t, b.clone, "worktree", "add", "-q", "--detach", other)
	os.WriteFile(filepath.Join(other, "precious"), []byte("x"), 0o644)
	if err := os.RemoveAll(a.Worktree()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, a.Worktree()); err != nil {
		t.Skip(err)
	}
	if err := b.remove(a); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(other, "precious")); err != nil {
		t.Errorf("the link's target was touched: %v", err)
	}
}

func TestRemoveRefusesWhatIsNotTheReview(t *testing.T) {
	b := newBench(t)
	a := b.create(t)

	outside := writeArea(t, t.TempDir(), "repo_pr-9", testLink)
	linked := a
	linked.Dir = filepath.Join(Root(b.spec.Workspace), "linked")
	if err := os.Symlink(a.Dir, linked.Dir); err != nil {
		t.Skip(err)
	}
	other := writeArea(t, b.spec.Workspace, "repo_other", testLink+"9")
	mismatched := a
	mismatched.Dir = other.Dir
	notReview := writeArea(t, b.spec.Workspace, "repo_plain", testLink+"8")
	os.WriteFile(notReview.SnapshotPath(), []byte(`{"schema":6}`), 0o644)

	for name, area := range map[string]Area{
		"outside reviews": outside, "symlinked folder": linked, "another review": mismatched, "no review snapshot": notReview,
	} {
		if err := b.remove(area); err == nil {
			t.Errorf("%s: removed", name)
		}
	}
	for _, dir := range []string{outside.Dir, a.Dir, other.Dir, notReview.Dir} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s was touched: %v", dir, err)
		}
	}
}
