package review

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/gittest"
	"github.com/gustaborges/work/internal/gitx"
)

// forge is a repository holding a pull request, and a clone of it.
type forge struct {
	remote, clone    string
	base, head, main string
}

func newForge(t *testing.T) forge {
	t.Helper()
	f := forge{remote: gittest.Repo(t)}
	f.base = gittest.Git(t, f.remote, "rev-parse", "HEAD")
	f.clone = filepath.Join(t.TempDir(), "repo")
	gittest.Git(t, f.remote, "clone", "-q", f.remote, f.clone)

	gittest.Git(t, f.remote, "checkout", "-q", "-b", "feature/x")
	gittest.Git(t, f.remote, "commit", "-q", "--allow-empty", "-m", "feature")
	f.head = gittest.Git(t, f.remote, "rev-parse", "HEAD")
	gittest.Git(t, f.remote, "update-ref", "refs/pull/1/head", f.head)
	gittest.Git(t, f.remote, "checkout", "-q", "main")
	gittest.Git(t, f.remote, "commit", "-q", "--allow-empty", "-m", "main moves on")
	f.main = gittest.Git(t, f.remote, "rev-parse", "HEAD")
	return f
}

func (f forge) source(urls ...string) Source {
	return Source{URLs: urls, HeadRef: "refs/pull/1/head", TargetBranch: "main"}
}

func privateRefs(t *testing.T, repo string) string {
	t.Helper()
	return gittest.Git(t, repo, "for-each-ref", "refs/work/")
}

func TestFetchResolvesHeadTargetAndBase(t *testing.T) {
	f := newForge(t)
	for name, src := range map[string]Source{
		"matching remote":         f.source("git@example.test:owner/repo.git", f.remote),
		"declared addresses":      f.source(filepath.Join(t.TempDir(), "gone"), f.remote+"/."),
		"no addresses use origin": f.source(),
	} {
		t.Run(name, func(t *testing.T) {
			got, release, err := Fetch(context.Background(), gitx.Open(f.clone), "k", src)
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if got.Head != f.head || got.Target != f.main || got.Base != f.base {
				t.Errorf("commits = %+v", got)
			}
			release()
			if refs := privateRefs(t, f.clone); refs != "" {
				t.Errorf("refs left behind: %s", refs)
			}
		})
	}
}

func TestFetchFailuresLeaveNoRefs(t *testing.T) {
	f := newForge(t)
	orphan := f.source()
	gittest.Git(t, f.remote, "checkout", "-q", "--orphan", "unrelated")
	gittest.Git(t, f.remote, "commit", "-q", "--allow-empty", "-m", "unrelated")
	gittest.Git(t, f.remote, "update-ref", "refs/pull/2/head", "HEAD")
	orphan.HeadRef = "refs/pull/2/head"
	missing := f.source()
	missing.HeadRef = "refs/pull/9/head"

	for name, src := range map[string]Source{
		"missing ref":        missing,
		"no common history":  orphan,
		"no reachable place": f.source(filepath.Join(t.TempDir(), "gone")),
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := Fetch(context.Background(), gitx.Open(f.clone), "k", src)
			if diag.ExitCode(err) != diag.ReviewFetchFailed.Code {
				t.Fatalf("err = %v, want review-fetch-failed", err)
			}
			if refs := privateRefs(t, f.clone); refs != "" {
				t.Errorf("refs left behind: %s", refs)
			}
		})
	}
}
