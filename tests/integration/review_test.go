// `work review` end to end without a terminal: the area a link produces, its
// rebuild and every failure that must leave nothing, or the old area, behind.
package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gustaborges/work/internal/bootstrap"
	"github.com/gustaborges/work/internal/config"
)

const reviewLink = "https://forge.test/owner/repo/pull/1"

// reviewBench is a repository holding a pull request from a fork, the user's
// clone of it and a configured Work home with the review fixture installed.
type reviewBench struct {
	t                           *testing.T
	bin                         string
	env                         []string
	home, workHome              string
	remote, clone, ws, pullHead string
}

func newReviewBench(t *testing.T) *reviewBench {
	t.Helper()
	needSeed(t)
	b := &reviewBench{t: t, bin: buildWorkBin(t)}
	b.env, b.home, b.workHome = ptyEnv(t)

	b.remote = filepath.Join(b.home, "remote")
	makeRepo(t, b.remote)
	root := filepath.Join(b.home, "src")
	b.clone = filepath.Join(root, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, root, "clone", "-q", b.remote, b.clone)

	// The head is on no branch of the target repository, as for a fork.
	gitIn(t, b.remote, "checkout", "-q", "-b", "fork-branch")
	b.commit("change.txt", "one\n")
	b.pullHead = gitIn(t, b.remote, "rev-parse", "HEAD")
	gitIn(t, b.remote, "update-ref", "refs/pull/1/head", b.pullHead)
	gitIn(t, b.remote, "checkout", "-q", "main")
	gitIn(t, b.remote, "branch", "-q", "-D", "fork-branch")

	b.ws = filepath.Join(b.home, "ws")
	cfg := config.Default()
	cfg.Workspace = b.ws
	cfg.RepositoryRoots = []string{root}
	cfg.RepositoryResolution.Locators = []string{bootstrap.LocatorPolicyEntry}
	if err := os.MkdirAll(filepath.Join(b.workHome, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(filepath.Join(b.workHome, "config", "work.json"), cfg); err != nil {
		t.Fatal(err)
	}
	b.env = envWith(b.env, "WORK_FIXTURE_REMOTE", b.remote)
	installPluginFixture(t, b.bin, b.env, "review-suite")
	return b
}

// commit adds a file to whatever the remote has checked out.
func (b *reviewBench) commit(name, content string) {
	b.t.Helper()
	if err := os.WriteFile(filepath.Join(b.remote, name), []byte(content), 0o644); err != nil {
		b.t.Fatal(err)
	}
	gitIn(b.t, b.remote, "add", name)
	gitIn(b.t, b.remote, "commit", "-q", "-m", name)
}

// updatePull moves the pull request forward and returns its new head.
func (b *reviewBench) updatePull() string {
	b.t.Helper()
	gitIn(b.t, b.remote, "checkout", "-q", "--detach", b.pullHead)
	b.commit("change.txt", "two\n")
	b.pullHead = gitIn(b.t, b.remote, "rev-parse", "HEAD")
	gitIn(b.t, b.remote, "update-ref", "refs/pull/1/head", b.pullHead)
	gitIn(b.t, b.remote, "checkout", "-q", "main")
	return b.pullHead
}

func (b *reviewBench) run(dir string, env []string, args ...string) (stdout, stderr string, code int) {
	b.t.Helper()
	cmd := exec.Command(b.bin, args...)
	cmd.Env, cmd.Dir = env, dir
	if dir == "" {
		cmd.Dir = b.home
	}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out.String(), errOut.String(), exit.ExitCode()
	}
	if err != nil {
		b.t.Fatal(err)
	}
	return out.String(), errOut.String(), 0
}

// review runs `work review` on the fixture link and fails unless it succeeds.
func (b *reviewBench) review(args ...string) string {
	b.t.Helper()
	out, errOut, code := b.run("", b.env, append([]string{"review", reviewLink}, args...)...)
	if code != 0 {
		b.t.Fatalf("work review exited %d\n%s%s", code, out, errOut)
	}
	return out
}

func (b *reviewBench) area() string { return filepath.Join(b.ws, "reviews", "repo_pr-1") }

// status is `work status --json` run inside the area.
func (b *reviewBench) status() map[string]any {
	b.t.Helper()
	out, errOut, code := b.run(filepath.Join(b.area(), "worktree"), b.env, "status", "--json")
	if code != 0 {
		b.t.Fatalf("work status exited %d: %s", code, errOut)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		b.t.Fatal(err)
	}
	return v
}

func (b *reviewBench) cloneRefs() string {
	b.t.Helper()
	return gitIn(b.t, b.clone, "for-each-ref")
}

func (b *reviewBench) noArea() {
	b.t.Helper()
	if entries, _ := os.ReadDir(filepath.Join(b.ws, "reviews")); len(entries) != 0 {
		b.t.Errorf("an area was left behind: %v", entries)
	}
}

func TestReviewFromALink(t *testing.T) {
	b := newReviewBench(t)
	mainHead := gitIn(t, b.remote, "rev-parse", "main")
	refs := b.cloneRefs()

	out := b.review()
	if !strings.Contains(out, "work: review ") || !strings.Contains(out, "work: path "+b.area()+"\n") {
		t.Errorf("unexpected output:\n%s", out)
	}
	wt := filepath.Join(b.area(), "worktree")
	if head := gitIn(t, wt, "rev-parse", "HEAD"); head != b.pullHead {
		t.Errorf("checked out %s, want %s", head, b.pullHead)
	}
	if branch := gitIn(t, wt, "rev-parse", "--abbrev-ref", "HEAD"); branch != "HEAD" {
		t.Errorf("worktree is on %q, want detached", branch)
	}
	if after := b.cloneRefs(); after != refs {
		t.Errorf("the clone's refs changed:\n%s\nwas\n%s", after, refs)
	}

	st := b.status()
	for key, want := range map[string]string{
		"start_mode": "review", "base_branch": "main", "base_commit": mainHead,
		"head_commit": b.pullHead, "branch": "feature/x", "location": wt,
	} {
		if st[key] != want {
			t.Errorf("status %s = %v, want %s", key, st[key], want)
		}
	}
	if links := st["links"].(map[string]any); links["scm.pull_request"] != reviewLink {
		t.Errorf("links = %v", links)
	}
}

func TestReviewRebuild(t *testing.T) {
	b := newReviewBench(t)
	b.review()
	id := b.status()["id"]
	note := filepath.Join(b.area(), "note.md")
	if err := os.WriteFile(note, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	head := b.updatePull()

	_, errOut, code := b.run("", b.env, "review", reviewLink)
	if code != 2 || !strings.Contains(errOut, "--yes") {
		t.Fatalf("rebuild without --yes exited %d: %s", code, errOut)
	}
	if _, err := os.Stat(note); err != nil {
		t.Fatalf("the area changed: %v", err)
	}

	b.review("--yes")
	if _, err := os.Stat(note); !os.IsNotExist(err) {
		t.Errorf("the note survived the rebuild: %v", err)
	}
	st := b.status()
	if st["id"] != id || st["head_commit"] != head {
		t.Errorf("status = %v, want id %v head %s", st, id, head)
	}
}

func TestReviewFetchFailureChangesNothing(t *testing.T) {
	b := newReviewBench(t)
	gone := b.remote + ".gone"

	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	move(b.remote, gone)
	_, errOut, code := b.run("", b.env, "review", reviewLink)
	if code != 73 {
		t.Fatalf("exited %d, want 73: %s", code, errOut)
	}
	b.noArea()

	move(gone, b.remote)
	b.review()
	note := filepath.Join(b.area(), "note.md")
	if err := os.WriteFile(note, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	move(b.remote, gone)
	if _, errOut, code := b.run("", b.env, "review", reviewLink, "--yes"); code != 73 {
		t.Fatalf("exited %d, want 73: %s", code, errOut)
	}
	if _, err := os.Stat(note); err != nil {
		t.Errorf("the area changed: %v", err)
	}
}

func TestReviewStarterWithoutReview(t *testing.T) {
	b := newReviewBench(t)
	for mode, want := range map[string]struct {
		code int
		text string
	}{"none": {72, "review-unsupported"}, "incomplete": {37, "head_ref"}} {
		_, errOut, code := b.run("", envWith(b.env, "WORK_FIXTURE_REVIEW", mode), "review", reviewLink)
		if code != want.code || !strings.Contains(errOut, want.text) {
			t.Errorf("%s: exited %d: %s", mode, code, errOut)
		}
		b.noArea()
	}
}

func TestReviewUsage(t *testing.T) {
	b := newReviewBench(t)
	out, _, code := b.run("", b.env, "review")
	if code != 0 || !strings.Contains(out, "work review <link>") {
		t.Errorf("bare `work review` exited %d:\n%s", code, out)
	}
	for _, args := range [][]string{
		{"review", "resume"}, {"review", "remove"}, {"review", reviewLink, "--json"},
		{"review", "a", "b"}, {"review", "--", "x"}, {"review", "resume", "x"},
	} {
		if _, errOut, code := b.run("", b.env, args...); code != 2 {
			t.Errorf("%v exited %d: %s", args, code, errOut)
		}
	}
	b.noArea()
}

func TestReviewsStayOutOfTheWorkCommands(t *testing.T) {
	b := newReviewBench(t)
	b.review()
	id := b.status()["id"].(string)

	for _, args := range [][]string{{"resume", id}, {"archive", id, "--yes"}, {"archive", b.area(), "--yes"}} {
		_, errOut, code := b.run("", b.env, args...)
		if code != 2 || !strings.Contains(errOut, "review") {
			t.Errorf("%v exited %d: %s", args, code, errOut)
		}
	}
	if _, errOut, code := b.run("", b.env, "resume"); code != 0 || !strings.Contains(errOut, "no Works to resume") {
		t.Errorf("work resume exited %d: %s", code, errOut)
	}
	if _, errOut, code := b.run("", b.env, "archive"); code != 2 {
		t.Errorf("work archive exited %d: %s", code, errOut)
	}
}
