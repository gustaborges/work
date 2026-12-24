package review

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gittest"
	"github.com/gustaborges/work/internal/gitx"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
)

// bench is a workspace and a clone with the pull request already fetched.
type bench struct {
	forge
	spec Spec
}

func newBench(t *testing.T) bench {
	t.Helper()
	f := newForge(t)
	gittest.Git(t, f.clone, "fetch", "-q", "origin", "refs/pull/1/head")
	h := workhome.At(t.TempDir())
	if err := h.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	return bench{forge: f, spec: Spec{
		Home: h, Workspace: t.TempDir(), SourceRepo: f.clone, Name: "pr-1",
		Starter: "s", StarterComponent: "p@m/s", Branch: "feature/x", TargetBranch: "main",
		Commits: Commits{Head: f.head, Target: f.main, Base: f.base},
		Links:   map[string]string{work.ReviewLinkKey: testLink, "github.issue": "https://example.test/i/1"},
		Meta:    map[string]any{"scm.pull_request.title": "A title"},
		Now:     time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC),
	}}
}

func (b bench) rows(t *testing.T) []projection.Work {
	t.Helper()
	db, err := projection.Open(b.spec.Home.DBFile())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	rows, err := db.List()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// cloneState is everything of the clone a review must not change.
func (b bench) cloneState(t *testing.T) string {
	t.Helper()
	return gittest.Git(t, b.clone, "for-each-ref") + "\n" + gittest.Git(t, b.clone, "rev-parse", "--abbrev-ref", "HEAD") +
		"\n" + gittest.Git(t, b.clone, "status", "--porcelain")
}

func (b bench) create(t *testing.T) Area {
	t.Helper()
	a, err := Create(context.Background(), b.spec)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return a
}

func TestCreate(t *testing.T) {
	b := newBench(t)
	before := b.cloneState(t)
	a := b.create(t)

	if a.Dir != filepath.Join(Root(b.spec.Workspace), "repo_pr-1") {
		t.Errorf("Dir = %s", a.Dir)
	}
	loaded, err := Load(a.Dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	w := loaded.State.Work
	if w.HeadCommit != b.head || w.BaseCommit != b.base || w.BaseBranch != "main" || w.Branch != "feature/x" {
		t.Errorf("work = %+v", w)
	}
	if !loaded.State.LinkDetails[work.ReviewLinkKey].Pinned || loaded.State.LinkDetails["github.issue"].Pinned {
		t.Errorf("only the reviewed link is pinned: %+v", loaded.State.LinkDetails)
	}
	if got := gittest.Git(t, a.Worktree(), "rev-parse", "HEAD"); got != b.head {
		t.Errorf("checked out %s", got)
	}
	if branch, _ := gitx.Open(a.Worktree()).CurrentBranch(); branch != "HEAD" {
		t.Errorf("worktree is on %q", branch)
	}
	if rows := b.rows(t); len(rows) != 1 || rows[0].ID != w.ID || rows[0].RepoName != "repo" {
		t.Errorf("rows = %+v", rows)
	}
	if after := b.cloneState(t); after != before {
		t.Errorf("clone changed:\n%s\nwas\n%s", after, before)
	}
}

func TestCreateFailureLeavesNothing(t *testing.T) {
	for _, step := range []string{"review-dir", "review-worktree", "review-snapshot", "review-index"} {
		t.Run(step, func(t *testing.T) {
			b := newBench(t)
			t.Setenv("WORK_FAIL_AT", step)
			if _, err := Create(context.Background(), b.spec); diag.ExitCode(err) != diag.MaterializationFailed.Code {
				t.Fatalf("err = %v", err)
			}
			if entries, _ := os.ReadDir(Root(b.spec.Workspace)); len(entries) != 0 {
				t.Errorf("left behind: %v", entries)
			}
			if worktrees := gittest.Git(t, b.clone, "worktree", "list"); strings.Count(worktrees, "\n") != 0 {
				t.Errorf("worktree left: %s", worktrees)
			}
			if rows := b.rows(t); len(rows) != 0 {
				t.Errorf("rows = %+v", rows)
			}
		})
	}
}

func TestRebuildKeepsIdentityAndDiscardsTheRest(t *testing.T) {
	b := newBench(t)
	a := b.create(t)

	state, err := work.Read(a.SnapshotPath())
	if err != nil {
		t.Fatal(err)
	}
	state.RecordCheck(work.ReviewLinkKey, "#1", &work.LinkStatus{Text: "open", Tone: work.ToneInfo}, b.spec.Now)
	state.RecordCheck("github.issue", "#i", nil, b.spec.Now)
	state.Meta["added.later"] = "x"
	state.Imports = map[string]work.ImportRecord{}
	if err := work.Write(a.SnapshotPath(), state); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(a.Dir, "notes", "note.md")
	os.MkdirAll(filepath.Dir(note), 0o755)
	os.WriteFile(note, []byte("x"), 0o644)
	os.WriteFile(filepath.Join(a.Worktree(), "scratch"), []byte("x"), 0o644)
	inode, _ := os.Stat(a.Dir)

	spec := b.spec
	spec.Now = b.spec.Now.Add(time.Hour)
	spec.Links = map[string]string{work.ReviewLinkKey: testLink, "github.issue": "https://example.test/i/2"}
	t.Chdir(filepath.Join(a.Dir, "notes"))
	got, err := Rebuild(context.Background(), a, spec)
	if err != nil {
		t.Fatalf("Rebuild: %v", err)
	}

	w := got.State.Work
	if w.ID != a.State.Work.ID || w.CreatedAt != a.State.Work.CreatedAt || w.LastAccessedAt == a.State.Work.LastAccessedAt {
		t.Errorf("identity not kept: %+v", w)
	}
	if after, _ := os.Stat(a.Dir); !os.SameFile(inode, after) {
		t.Error("the folder was replaced")
	}
	for _, gone := range []string{note, filepath.Join(a.Worktree(), "scratch")} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s survived", gone)
		}
	}
	if got.State.Meta["added.later"] != nil {
		t.Error("meta was not replaced")
	}
	if d := got.State.LinkDetails[work.ReviewLinkKey]; d.Status == nil || d.Status.Text != "open" || !d.Pinned {
		t.Errorf("status of the unchanged link lost: %+v", d)
	}
	if _, ok := got.State.LinkDetails["github.issue"]; ok {
		t.Error("details of a changed link kept")
	}
	if rows := b.rows(t); len(rows) != 1 || rows[0].LastAccessedAt != w.LastAccessedAt {
		t.Errorf("rows = %+v", rows)
	}
}

func TestInterruptedRebuildIsRepaired(t *testing.T) {
	b := newBench(t)
	a := b.create(t)
	os.WriteFile(filepath.Join(a.Dir, "note"), []byte("x"), 0o644)

	t.Setenv("WORK_FAIL_AT", "review-rebuild")
	if _, err := Rebuild(context.Background(), a, b.spec); err == nil {
		t.Fatal("Rebuild succeeded")
	}
	found, ok, err := Find(b.spec.Workspace, testLink)
	if err != nil || !ok {
		t.Fatalf("the review is no longer listed: %v", err)
	}
	t.Setenv("WORK_FAIL_AT", "")
	if _, err := Rebuild(context.Background(), found, b.spec); err != nil {
		t.Fatalf("repair: %v", err)
	}
	if got := gittest.Git(t, a.Worktree(), "rev-parse", "HEAD"); got != b.head {
		t.Errorf("checked out %s", got)
	}
}
