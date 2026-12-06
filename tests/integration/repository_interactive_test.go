//go:build unix

package integration

import (
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

func TestRepositoryInteractiveNavigationAndSave(t *testing.T) {
	needSeed(t)
	bin := buildWorkBin(t)
	env, _, _ := ptyEnv(t)
	c := newConsoleSize(t, pty.Winsize{Rows: 18, Cols: 60}, bin, env, "repository")
	c.expect("Repository discovery")
	c.send("\r")
	repositoryScreen(c, "Directory")
	c.send("\x1b")
	repositoryScreen(c, "Configured locators")
	c.send("\x1b[C")
	repositoryScreen(c, "Locators are tried")
	c.send("\r")
	repositoryScreen(c, "Edit search order")
	c.send("\r")
	repositoryScreen(c, "Apply this search order?")
	c.send("\x1b")
	// Wait for the editor repaint before sending another Escape.
	repositoryScreen(c, "↑ ↓ reorder")
	c.send("\x1b")
	repositoryScreen(c, "Locators are tried")
	c.send("\x1b")
	if code := c.wait(); code != 0 {
		t.Fatalf("browse exit %d: %s", code, c.snapshot())
	}
	if strings.Contains(c.snapshot(), "Changes saved successfully") {
		t.Fatal("browse-only session reported saving")
	}

	c = newConsoleSize(t, pty.Winsize{Rows: 24, Cols: 80}, bin, env, "repository")
	c.expect("Repository discovery")
	c.send("\r")
	c.expect("Directory")
	c.send(t.TempDir() + "\r")
	c.expect("Search root added")
	c.send("\x1b")
	c.expect("✔ Changes saved successfully.")
	if code := c.wait(); code != 0 {
		t.Fatalf("save exit %d: %s", code, c.snapshot())
	}
}

func repositoryScreen(c *console, text string) {
	c.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(c.screen(), text) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.t.Fatalf("expected current screen %q: %s", text, c.screen())
}

func TestRepositoryReorderTerminalSequences(t *testing.T) {
	bin := buildWorkBin(t)
	for _, keys := range []struct{ name, up, down string }{
		{"alt-arrows", "\x1b[1;3A", "\x1b[1;3B"},
		{"xterm", "\x1b[1;5A", "\x1b[1;5B"},
		{"rxvt", "\x1bOa", "\x1bOb"},
	} {
		t.Run(keys.name, func(t *testing.T) {
			env, dir, _ := ptyEnv(t)
			for _, alias := range []string{"a", "b"} {
				installPluginFixtureIn(t, env, alias, "admin-suite")
			}
			hubRun(t, bin, env, dir, "repository", "policy", "replace", "admin-suite@a/clone", "admin-suite@b/clone")
			c := newConsoleIn(t, dir, bin, env, "repository")
			repositoryScreen(c, "Repository discovery")
			c.send("\x1b[C\r")
			repositoryScreen(c, "↑ ↓ reorder")
			repositoryScreen(c, "1. admin-suite@a/clone")
			repositoryScreen(c, "2. admin-suite@b/clone")
			c.send(keys.down + keys.up + keys.down + "\r")
			repositoryScreen(c, "Apply this search order?")
			repositoryScreen(c, "1. admin-suite@b/clone")
			repositoryScreen(c, "2. admin-suite@a/clone")
			c.send("\x1b[B\r")
			repositoryScreen(c, "Search order saved")
			c.send("\x1b")
			if code := c.wait(); code != 0 {
				t.Fatal(code, c.screen())
			}
			out := hubRun(t, bin, env, dir, "repository", "policy", "list", "--json")
			a, b := strings.Index(out, "admin-suite@a/clone"), strings.Index(out, "admin-suite@b/clone")
			if a < 0 || b < 0 || a < b {
				t.Fatal("reordering did not persist: " + out)
			}
		})
	}
}

func TestRepositoryInteractivePreservesHiddenAndRejectsDisabledSelection(t *testing.T) {
	bin := buildWorkBin(t)
	env, dir, _ := ptyEnv(t)
	for _, alias := range []string{"a", "b", "hidden"} {
		installPluginFixtureIn(t, env, alias, "admin-suite")
	}
	hubRun(t, bin, env, dir, "plugin", "disable", "admin-suite@hidden")
	hubRun(t, bin, env, dir, "repository", "policy", "replace", "admin-suite@a/clone", "admin-suite@hidden/clone")
	before := hubRun(t, bin, env, dir, "repository", "policy", "list", "--json")

	c := newConsoleIn(t, dir, bin, env, "repository")
	repositoryScreen(c, "Repository discovery")
	c.send("\x1b[C\r")
	repositoryScreen(c, "↑ ↓ reorder")
	c.send("\r")
	repositoryScreen(c, "Apply this search order?")
	c.send("\x1b[B\r")
	repositoryScreen(c, "Search order saved")
	if after := hubRun(t, bin, env, dir, "repository", "policy", "list", "--json"); after != before {
		t.Fatalf("applying an unchanged visible order changed the policy:\nbefore: %s\nafter: %s", before, after)
	}

	c.send("\ra")
	repositoryScreen(c, "Add to search order")
	repositoryScreen(c, "admin-suite@b/clone · Team clone")
	c.send("\r\r")
	repositoryScreen(c, "Apply this search order?")
	repositoryScreen(c, "2. admin-suite@b/clone")
	hubRun(t, bin, env, dir, "plugin", "disable", "admin-suite@b")
	c.send("\x1b[B\r")
	repositoryScreen(c, "locator availability changed; reopen the order editor")
	if after := hubRun(t, bin, env, dir, "repository", "policy", "list", "--json"); after != before {
		t.Fatalf("applying a stale review changed the policy:\nbefore: %s\nafter: %s", before, after)
	}
	repositoryScreen(c, "Locators are tried")
	c.send("\r")
	repositoryScreen(c, "↑ ↓ reorder")
	if screen := c.screen(); strings.Contains(screen, "admin-suite@b/clone") || !strings.Contains(screen, "1. Team clone") {
		t.Fatalf("reopened editor did not use the refreshed policy: %s", screen)
	}
	c.send("\x1b")
	repositoryScreen(c, "Locators are tried")
	c.send("\x1b")
	if code := c.wait(); code != 0 {
		t.Fatal(code, c.screen())
	}
}
