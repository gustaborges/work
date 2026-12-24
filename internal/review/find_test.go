package review

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
)

const testLink = "https://example.test/owner/repo/pull/1"

// writeArea materializes a valid review snapshot in <ws>/reviews/<name>.
func writeArea(t *testing.T, ws, name, link string) Area {
	t.Helper()
	dir := filepath.Join(Root(ws), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC).Format(time.RFC3339)
	s := &work.State{Schema: work.Schema, Work: work.WorkSection{
		ID: "01JB" + name, Status: work.StatusInProgress, StartMode: work.StartModeReview, Starter: "s",
		Branch: "feature/x", BaseBranch: "main", BaseCommit: strings.Repeat("a", 40), HeadCommit: strings.Repeat("b", 40),
		CreatedAt: now, LastAccessedAt: now,
	}}
	s.SetLink(work.ReviewLinkKey, link, true)
	a := Area{Dir: dir, State: s}
	if err := work.Write(a.SnapshotPath(), s); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestNewDir(t *testing.T) {
	ws := t.TempDir()
	cases := []struct{ name, branch, want string }{
		{"pr-123", "feature/x", "repo_pr-123"},
		{"a_b/c d", "x", "repo_a-b-c-d"},
		{"../..", "x", "repo_..-"},
		{"ação.1", "x", "repo_ação.1"},
	}
	for _, c := range cases {
		dir, err := NewDir(ws, "repo", c.name, c.branch, testLink)
		if err != nil {
			t.Fatalf("%q: %v", c.name, err)
		}
		if filepath.Dir(dir) != Root(ws) {
			t.Errorf("%q escaped the reviews folder: %s", c.name, dir)
		}
		if c.name != "../.." && filepath.Base(dir) != c.want {
			t.Errorf("%q: folder = %s, want %s", c.name, filepath.Base(dir), c.want)
		}
	}

	// No name: the branch and a hash of the link.
	dir, err := NewDir(ws, "repo", "", "feature/x", testLink)
	if err != nil {
		t.Fatal(err)
	}
	if base := filepath.Base(dir); !strings.HasPrefix(base, "repo_feature-x-") || len(base) != len("repo_feature-x-")+8 {
		t.Errorf("unnamed folder = %s", base)
	}

	// A homonymous repository already took the folder.
	writeArea(t, ws, "repo_pr-123", "https://example.test/other/repo/pull/123")
	dir, err = NewDir(ws, "repo", "pr-123", "x", testLink)
	if err != nil {
		t.Fatal(err)
	}
	if base := filepath.Base(dir); !strings.HasPrefix(base, "repo_pr-123-") {
		t.Errorf("colliding folder = %s", base)
	}

	long, err := NewDir(ws, "repo", strings.Repeat("é", 200), "x", testLink)
	if err != nil || len(filepath.Base(long)) > maxNameBytes+len("repo_") {
		t.Errorf("long name: %s, %v", long, err)
	}
}

func TestFindByLink(t *testing.T) {
	ws := t.TempDir()
	if _, ok, err := Find(ws, testLink); ok || err != nil {
		t.Fatalf("empty workspace: %v %v", ok, err)
	}
	writeArea(t, ws, "repo_pr-2", "https://example.test/owner/repo/pull/2")
	want := writeArea(t, ws, "repo_pr-1", testLink)
	if err := os.MkdirAll(filepath.Join(Root(ws), "junk"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, ok, err := Find(ws, testLink)
	if err != nil || !ok || got.Dir != want.Dir || got.RepoName() != "repo" {
		t.Fatalf("Find = %+v %v %v", got, ok, err)
	}
}

func TestLockRefusesASecondHolder(t *testing.T) {
	h := workhome.At(t.TempDir())
	release, err := Lock(context.Background(), h, "ws", testLink)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(context.Background(), h, "ws", testLink); diag.ExitCode(err) != diag.ReviewBusy.Code {
		t.Fatalf("second Lock = %v, want review-busy", err)
	}
	other, err := Lock(context.Background(), h, "ws", testLink+"0")
	if err != nil {
		t.Fatalf("another review: %v", err)
	}
	other()
	release()
	again, err := Lock(context.Background(), h, "ws", testLink)
	if err != nil {
		t.Fatalf("after release: %v", err)
	}
	again()
}
