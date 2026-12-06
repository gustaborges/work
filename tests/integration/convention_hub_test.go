//go:build unix

// PTY coverage for `work convention` with no subcommand — this codebase's
// first genuinely interactive hub (F4 Phase 7, US5; ADR-0011/FR-030, research
// R16): unlike `work plugin`/`work repository`, it is not deferred to F7.
package integration

import (
	"github.com/gustaborges/work/internal/bootstrap"
	"github.com/gustaborges/work/internal/workhome"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Details expose provenance and literal patterns; only Use convention saves.
func TestConventionHubDetailsAndSaveAcknowledgement(t *testing.T) {
	needSeed(t)
	bin := buildWorkBin(t)
	env, homeDir, workHome := ptyEnv(t)
	installPluginFixture(t, bin, env, "specific-starter")
	if err := bootstrap.EnsureSeed(workhome.At(workHome)); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(homeDir, "src", "demo")
	makeRepo(t, repo)
	c := newConsoleIn(t, repo, bin, env, "convention")
	managerScreen(c, "Branch convention", "No branch convention selected.", "specific-starter@suite", "Enter details")
	if strings.Contains(c.screen(), "{slug}") {
		t.Fatal("picker leaked pattern previews")
	}
	c.send("\r")
	managerScreen(c, "Convention", "specific-starter@suite/gitflow", "Source", "Branch patterns", "Use convention")
	assertConventionShow(t, bin, env, repo, "work: convention not set")
	c.send("\x1b")
	managerScreen(c, "Branch convention", "Enter details")
	c.send("\r")
	managerScreen(c, "Use convention")
	c.send("\x1b[B\r")
	c.expect("Changes saved successfully.")
	if code := c.wait(); code != 0 {
		t.Fatalf("exit %d: %s", code, c.screen())
	}
	if n := strings.Count(c.screen(), "Changes saved successfully."); n != 1 {
		t.Fatalf("got %d receipts", n)
	}
	c.mu.Lock()
	raw := string(c.raw)
	c.mu.Unlock()
	if restored, receipt := strings.LastIndex(raw, "\x1b[?1049l"), strings.Index(raw, "Changes saved successfully."); restored < 0 || receipt < restored {
		t.Fatal("receipt must follow terminal restoration")
	}
	for _, unwanted := range []string{"Equivalent", "{slug}", "Branch convention saved"} {
		if strings.Contains(c.screen(), unwanted) {
			t.Fatal("verbose receipt survived", c.screen())
		}
	}
	assertConventionShow(t, bin, env, repo, "work: convention specific-starter@suite/gitflow")
	c = newConsoleIn(t, repo, bin, env, "convention")
	managerScreen(c, "Branch convention", "Current", "specific-starter@suite")
	c.send("\r")
	managerScreen(c, "Current convention", "Branch patterns")
	if strings.Contains(c.screen(), "Use convention") {
		t.Fatal("current convention offered a save")
	}
	c.send("\x1b")
	managerScreen(c, "Branch convention", "Enter details")
	c.send("\x1b")
	if code := c.wait(); code != 0 {
		t.Fatal(code, c.screen())
	}
	if strings.Contains(c.screen(), "Changes saved successfully.") {
		t.Fatal("read-only details saved")
	}
	c = newConsoleIn(t, repo, bin, env, "convention")
	managerScreen(c, "Branch convention", "Enter details")
	c.send("\x1b[B\r")
	managerScreen(c, "work-reference@builtin/freeform", "Included with Work", "Use convention")
	c.send("\x1b[B\r")
	c.expect("Changes saved successfully.")
	if code := c.wait(); code != 0 {
		t.Fatal(code, c.screen())
	}
	assertConventionShow(t, bin, env, repo, "work: convention work-reference@builtin/freeform")
}

func TestConventionHubDisambiguatesPlugins(t *testing.T) {
	bin := buildWorkBin(t)
	env, dir, _ := ptyEnv(t)
	repo := filepath.Join(dir, "repo")
	makeRepo(t, repo)
	for _, marketplace := range []string{"a", "b"} {
		installPluginFixtureIn(t, env, marketplace, "admin-suite")
	}
	c := newConsoleIn(t, repo, bin, env, "convention")
	managerScreen(c, "admin-team", "admin-suite@a", "admin-suite@b", "Enter details")
	if strings.Contains(c.screen(), "{slug}") {
		t.Fatal("list includes patterns")
	}
	c.send("\r")
	managerScreen(c, "admin-suite@a/admin-team", "Marketplace", "Source", "Use convention")
	c.send("\x1b")
	managerScreen(c, "Branch convention", "Enter details")
	c.send("\x1b")
	if code := c.wait(); code != 0 {
		t.Fatal(code, c.screen())
	}
	hubRun(t, bin, env, repo, "convention", "set", "admin-suite@b/admin-team")
	hubRun(t, bin, env, repo, "plugin", "disable", "admin-suite@b")
	c = newConsoleIn(t, repo, bin, env, "convention")
	managerScreen(c, "Current convention unavailable", "Plugin disabled", "admin-suite@a", "Enter details")
	// The disabled provider is mentioned only by the remembered-choice warning.
	if strings.Count(c.screen(), "admin-suite@b") != 1 {
		t.Fatal("disabled provider still contributes an option", c.screen())
	}
	c.send("\r")
	managerScreen(c, "admin-suite@a/admin-team", "Use convention")
	c.send("\x1b")
	managerScreen(c, "Branch convention", "Enter details")
	c.send("\x1b")
	if code := c.wait(); code != 0 {
		t.Fatal(code, c.screen())
	}
	assertConventionShow(t, bin, env, repo, "unavailable")
}

// TestConventionHubNonInteractiveFailsUsageWithNoSelector (T062): a
// non-interactive bare `work convention` never opens the hub.
func TestConventionHubNonInteractiveFailsUsageWithNoSelector(t *testing.T) {
	needSeed(t)
	bin := buildWorkBin(t)
	env, homeDir, _ := ptyEnv(t)
	repo := filepath.Join(homeDir, "src", "demo")
	makeRepo(t, repo)

	cmd := exec.Command(bin, "convention")
	cmd.Env = env
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	ee, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("expected a non-zero exit, got err=%v\n%s", err, out)
	}
	if ee.ExitCode() != 2 {
		t.Fatalf("exit = %d, want 2\n%s", ee.ExitCode(), out)
	}
	if !strings.Contains(string(out), "usage:") {
		t.Errorf("stderr missing usage token: %s", out)
	}
}

// assertConventionShow runs `work convention show` non-interactively from dir
// and asserts its stdout contains want.
func assertConventionShow(t *testing.T, bin string, env []string, dir, want string) {
	t.Helper()
	cmd := exec.Command(bin, "convention", "show")
	cmd.Env = env
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("convention show: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), want) {
		t.Errorf("convention show = %q, want to contain %q", out, want)
	}
}
