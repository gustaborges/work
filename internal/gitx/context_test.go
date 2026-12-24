package gitx

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFetchRefsWritesOnlyTheRequestedRefs(t *testing.T) {
	remote := newRepo(t)
	git(t, remote, "tag", "v1")
	git(t, remote, "update-ref", "refs/pull/1/head", "HEAD")
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, remote, "clone", "-q", "--no-tags", remote, clone)
	before := git(t, clone, "rev-parse", "refs/remotes/origin/main")
	git(t, remote, "commit", "-q", "--allow-empty", "-m", "more")

	repo := Open(clone)
	err := repo.FetchRefs(context.Background(), "origin", "+refs/pull/1/head:refs/work/x/head", "+refs/heads/main:refs/work/x/target")
	if err != nil {
		t.Fatalf("FetchRefs: %v", err)
	}
	if got := git(t, clone, "rev-parse", "refs/remotes/origin/main"); got != before {
		t.Errorf("remote-tracking branch moved to %s", got)
	}
	if tags := git(t, clone, "tag"); tags != "" {
		t.Errorf("tags fetched: %q", tags)
	}
	if got, want := git(t, clone, "rev-parse", "refs/work/x/target"), git(t, remote, "rev-parse", "main"); got != want {
		t.Errorf("target = %s, want %s", got, want)
	}
	if err := repo.DeleteRef("refs/work/x/head"); err != nil {
		t.Fatalf("DeleteRef: %v", err)
	}
	if ok, _ := repo.ShowRefVerify("refs/work/x/head"); ok {
		t.Error("ref still exists")
	}
	if err := repo.DeleteRef("refs/work/x/head"); err != nil {
		t.Errorf("DeleteRef of a missing ref: %v", err)
	}
	if err := repo.FetchRefs(context.Background(), "origin", "refs/heads/nope:refs/work/x/head"); err == nil {
		t.Error("fetching a missing ref succeeded")
	}
}

func TestWorktreeAddDetached(t *testing.T) {
	repo := newRepo(t)
	head := git(t, repo, "rev-parse", "HEAD")
	wt := filepath.Join(t.TempDir(), "wt")
	r := Open(repo)
	if err := r.WorktreeAddDetached(wt, head); err != nil {
		t.Fatalf("WorktreeAddDetached: %v", err)
	}
	if branch, _ := Open(wt).CurrentBranch(); branch != "HEAD" {
		t.Errorf("worktree is on %q, want detached", branch)
	}
	// A registration whose directory vanished must not block the next one.
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	if err := r.WorktreeAddDetached(wt, head); err != nil {
		t.Fatalf("WorktreeAddDetached over a stale registration: %v", err)
	}
	common, err := Open(wt).CommonDir()
	if err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(filepath.Join(repo, ".git"))
	got, _ := filepath.EvalSymlinks(common)
	if got != real {
		t.Errorf("CommonDir = %q, want %q", got, real)
	}
}
