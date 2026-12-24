//go:build unix

// PTY coverage for `work convention` with no subcommand — this codebase's
// first genuinely interactive hub (F4 Phase 7, US5; ADR-0011/FR-030, research
// R16): unlike `work plugin`/`work repository`, it is not deferred to F7.
package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gustaborges/work/internal/bootstrap"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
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
	wt := conventionWorktree(t, repo, work.StatusInProgress)
	c := newConsoleIn(t, wt, bin, env, "convention")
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
	c = newConsoleIn(t, wt, bin, env, "convention")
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
	c = newConsoleIn(t, wt, bin, env, "convention")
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
	wt := conventionWorktree(t, repo, work.StatusInProgress)
	c := newConsoleIn(t, wt, bin, env, "convention")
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
	c = newConsoleIn(t, wt, bin, env, "convention")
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

// conventionWorktree builds a canonical Work with a real linked Git checkout.
// Contribution mode leaves repository convention memory unset for picker tests.
func conventionWorktree(t *testing.T, repo, status string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), status, "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(dir, "worktree")
	gitIn(t, repo, "worktree", "add", "-q", "-b", "convention-work", wt)
	state := &work.State{Schema: work.Schema, Work: work.WorkSection{
		ID: "convention-work", Status: status, StartMode: work.StartModeContribution,
		Starter: "test", Branch: "convention-work", BaseBranch: "main",
		CreatedAt: "2026-01-01T00:00:00Z", LastAccessedAt: "2026-01-01T00:00:00Z",
	}}
	if status == work.StatusArchived {
		state.Work.ArchivedAt = state.Work.LastAccessedAt
	}
	if err := work.Write(filepath.Join(dir, "work-state.json"), state); err != nil {
		t.Fatal(err)
	}
	return wt
}

func TestConventionHubRequiresWorkBeforeTerminalOrAdministration(t *testing.T) {
	bin := buildWorkBin(t)
	for _, name := range []string{"unrelated", "clone", "invalid-json", "invalid-state", "valid-work-without-git", "json-flag", "argument", "unknown-flag"} {
		t.Run(name, func(t *testing.T) {
			env, dir, home := ptyEnv(t)
			cwd := dir
			args := []string{"convention"}
			code, diagnostic := 21, "No Work found for the current directory."
			switch name {
			case "clone":
				cwd = filepath.Join(dir, "repo")
				makeRepo(t, cwd)
			case "invalid-json", "invalid-state":
				cwd = filepath.Join(dir, "in-progress", "broken", "worktree", "nested")
				if err := os.MkdirAll(cwd, 0o755); err != nil {
					t.Fatal(err)
				}
				data := "broken"
				if name == "invalid-state" {
					data = `{"schema":3,"work":{"id":"broken"}}`
				}
				if err := os.WriteFile(filepath.Join(dir, "in-progress", "broken", "work-state.json"), []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
				code, diagnostic = 25, "cannot read a valid canonical Work snapshot"
			case "valid-work-without-git":
				repo := filepath.Join(dir, "repo")
				makeRepo(t, repo)
				cwd = filepath.Dir(conventionWorktree(t, repo, work.StatusInProgress))
				code, diagnostic = 2, "not inside a git repository"
			case "json-flag":
				args = append(args, "--json")
				code, diagnostic = 2, "--json requires a concrete read action"
			case "argument":
				args = append(args, "extra")
				// Cobra's existing NoArgs failure is an unstructured error (exit 1).
				code, diagnostic = 1, "something went wrong"
			case "unknown-flag":
				args = append(args, "--unknown")
				code, diagnostic = 2, "unknown flag: --unknown"
			}
			// A corrupt home must not mask absent or invalid Work diagnostics.
			if name == "clone" || strings.HasPrefix(name, "invalid-") {
				configPath := workhome.At(home).ConfigFile()
				if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(configPath, []byte("broken"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			before := adminTree(t, filepath.Dir(dir))
			c := newConsoleIn(t, cwd, bin, env, args...)
			if got := c.wait(); got != code {
				t.Fatalf("exit %d, want %d: %s", got, code, c.snapshot())
			}
			if output := c.snapshot(); !strings.Contains(output, diagnostic) {
				t.Fatalf("missing %q: %s", diagnostic, output)
			}
			c.mu.Lock()
			raw := string(c.raw)
			c.mu.Unlock()
			// Diagnostic colors are allowed; session setup must never run.
			for _, control := range []string{"\x1b[?1049h", "\x1b[?25l", "\x1b[6n"} {
				if strings.Contains(raw, control) {
					t.Fatalf("terminal initialized: %q", raw)
				}
			}
			if !reflect.DeepEqual(before, adminTree(t, filepath.Dir(dir))) {
				t.Fatal("rejected hub changed state")
			}
		})
	}
}

func TestConventionHubCanonicalWorkDiscovery(t *testing.T) {
	bin := buildWorkBin(t)
	for _, name := range []string{"worktree", "nested", "symlink", "archived"} {
		t.Run(name, func(t *testing.T) {
			env, dir, home := ptyEnv(t)
			repo := filepath.Join(dir, "repo")
			makeRepo(t, repo)
			status := work.StatusInProgress
			if name == "archived" {
				status = work.StatusArchived
			}
			wt := conventionWorktree(t, repo, status)
			cwd := wt
			if name == "nested" || name == "symlink" {
				cwd = filepath.Join(wt, "nested", "deep")
				if err := os.MkdirAll(cwd, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if name == "symlink" {
				link := filepath.Join(dir, "linked-directory")
				if err := os.Symlink(cwd, link); err != nil {
					t.Fatal(err)
				}
				cwd = link
			}
			beforeHome, beforeWork := adminTree(t, home), adminTree(t, filepath.Dir(wt))
			c := newConsoleIn(t, cwd, bin, env, "convention")
			managerScreen(c, "Branch convention", "No available conventions", "Esc exit")
			c.send("\x1b")
			if code := c.wait(); code != 0 {
				t.Fatal(code, c.snapshot())
			}
			if !reflect.DeepEqual(beforeHome, adminTree(t, home)) || !reflect.DeepEqual(beforeWork, adminTree(t, filepath.Dir(wt))) {
				t.Fatal("read-only picker changed state")
			}
		})
	}
}
