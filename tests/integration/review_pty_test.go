//go:build unix

// The review lists and the rebuild confirmation, over a real terminal.
package integration

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// shellTarget points the hand-off at a file the test can read back.
func (b *reviewBench) shellTarget() (env []string, read func() string) {
	b.t.Helper()
	file := filepath.Join(b.t.TempDir(), "cd")
	return envWith(b.env, "WORK_CD_FILE", file), func() string {
		data, _ := os.ReadFile(file)
		return string(data)
	}
}

func (b *reviewBench) note() string {
	b.t.Helper()
	note := filepath.Join(b.area(), "note.md")
	if err := os.WriteFile(note, []byte("mine"), 0o644); err != nil {
		b.t.Fatal(err)
	}
	return note
}

func TestReviewDecliningKeepsTheArea(t *testing.T) {
	b := newReviewBench(t)
	b.review()
	note := b.note()

	c := newConsole(t, b.bin, b.env, "review", reviewLink)
	c.expect("Rebuild the review")
	c.send("\r") // "No" is the default
	if code := c.wait(); code != 20 {
		t.Fatalf("exited %d, want 20\n%s", code, c.screen())
	}
	if _, err := os.Stat(note); err != nil {
		t.Errorf("the area changed: %v", err)
	}
}

func TestReviewResumeList(t *testing.T) {
	b := newReviewBench(t)
	b.review()
	note := b.note()
	env, target := b.shellTarget()

	c := newConsole(t, b.bin, env, "review", "resume")
	c.expect("Resume a Review")
	for _, want := range []string{"repo  Add link descriptions", "octocat • feature/x", "go", "review"} {
		c.expect(want)
	}
	c.send("\r")
	if code := c.wait(); code != 0 {
		t.Fatalf("Enter exited %d\n%s", code, c.screen())
	}
	if target() != b.area() {
		t.Errorf("shell target = %q, want %q", target(), b.area())
	}
	if _, err := os.Stat(note); err != nil {
		t.Errorf("Enter changed the area: %v", err)
	}

	head := b.updatePull()
	c = newConsole(t, b.bin, env, "review", "resume")
	c.expect("Resume a Review")
	c.send("r")
	c.expect("Rebuild the review")
	c.send("y")
	if code := c.wait(); code != 0 {
		t.Fatalf("r exited %d\n%s", code, c.screen())
	}
	if got := gitIn(t, filepath.Join(b.area(), "worktree"), "rev-parse", "HEAD"); got != head {
		t.Errorf("head = %s, want %s", got, head)
	}
}

func TestReviewRemove(t *testing.T) {
	b := newReviewBench(t)
	b.review()
	b.note()
	refs := b.cloneRefs()
	env, target := b.shellTarget()

	c := newConsole(t, b.bin, env, "review", "remove")
	c.expect("Remove a Review")
	c.send("\r")
	c.expect("Remove the review")
	c.send("\r") // "No" is the default
	if code := c.wait(); code != 20 {
		t.Fatalf("declining exited %d\n%s", code, c.screen())
	}
	if _, err := os.Stat(b.area()); err != nil {
		t.Fatalf("declining removed the area: %v", err)
	}

	cmd := newConsoleIn(t, filepath.Join(b.area(), "worktree"), b.bin, env, "review", "remove")
	cmd.expect("Remove a Review")
	cmd.send("\r")
	cmd.expect("Remove the review")
	cmd.send("y")
	cmd.expect("work: removed review ")
	if code := cmd.wait(); code != 0 {
		t.Fatalf("exited %d\n%s", code, cmd.screen())
	}
	b.noArea()
	if target() != b.ws {
		t.Errorf("shell target = %q, want the workspace root %q", target(), b.ws)
	}
	if after := b.cloneRefs(); after != refs {
		t.Errorf("the clone's refs changed:\n%s\nwas\n%s", after, refs)
	}
	if _, errOut, code := b.run("", b.env, "review", reviewLink); code != 0 {
		t.Errorf("reviewing again exited %d: %s", code, errOut)
	}
}

func TestReviewChoosingAReviewer(t *testing.T) {
	b := newReviewBench(t, append(slices.Clone(reviewTools),
		`{"name":"reviewer-a","role":"reviewer","display_name":"Blocked Reviewer","requires":[{"capability":"test.missing"}]}`)...)
	env := envWith(b.env, "WORK_FIXTURE_REVIEWER", "read")

	c := newConsole(t, b.bin, env, "review", reviewLink)
	for _, want := range []string{"Blocked Reviewer", "nothing provides test.missing", "Fixture Reviewer"} {
		c.expect(want)
	}
	c.send("\x1b")
	if code := c.wait(); code != 20 {
		t.Fatalf("cancelling exited %d\n%s", code, c.screen())
	}
	b.noArea()

	c = newConsole(t, b.bin, env, "review", reviewLink)
	c.expect("Fixture Reviewer")
	c.send("\r")
	c.expect("reviewer: opened in")
	c.send("hello\r")
	c.expect(`reviewer: read "hello"`)
	if code := c.wait(); code != 0 {
		t.Fatalf("exited %d\n%s", code, c.screen())
	}
}

func TestReviewerOwnsCtrlC(t *testing.T) {
	b := newReviewBench(t, reviewTools...)
	env, target := b.shellTarget()
	c := newConsole(t, b.bin, envWith(env, "WORK_FIXTURE_REVIEWER", "interrupt"), "review", reviewLink)
	c.expect("reviewer: waiting")
	c.send("\x03")
	c.expect("reviewer: caught the interrupt")
	if code := c.wait(); code != 0 {
		t.Fatalf("exited %d\n%s", code, c.screen())
	}
	if target() != b.area() {
		t.Errorf("shell target = %q", target())
	}
}
