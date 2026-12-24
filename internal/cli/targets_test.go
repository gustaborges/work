package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/workhome"
)

func TestResolveTarget(t *testing.T) {
	ws := t.TempDir()
	active := filepath.Join(ws, "in-progress", "repo_topic")
	archived := filepath.Join(ws, "archived", "old")
	damaged := filepath.Join(ws, "in-progress", "broken")
	statusSnapshot(t, active, "active-id", false)
	statusSnapshot(t, archived, "archived-id", true)
	clone := filepath.Join(t.TempDir(), "repo")
	for _, dir := range []string{filepath.Join(active, "worktree", "src"), damaged, clone} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(active, "worktree", "src", "main.go")
	for path, content := range map[string]string{file: "package main", filepath.Join(damaged, "work-state.json"): "{"} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	home := workhome.At(filepath.Join(t.TempDir(), "dotwork"))

	found := map[string]string{
		"active-id":                              "active-id",
		"archived-id":                            "archived-id",
		active:                                   "active-id",
		file:                                     "active-id",
		filepath.Join(active, "worktree"):        "active-id",
		filepath.Join(active, "work-state.json"): "active-id",
		archived:                                 "archived-id",
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(filepath.Join(active, "worktree"), alias); err == nil {
		found[alias] = "active-id"
	}
	for arg, id := range found {
		c, err := resolveTarget(context.Background(), home, ws, arg)
		if err != nil || c.State.Work.ID != id {
			t.Errorf("%s: %v", arg, err)
		}
	}
	t.Chdir(filepath.Join(active, "worktree"))
	if c, err := resolveTarget(context.Background(), home, ws, "."); err != nil || c.State.Work.ID != "active-id" {
		t.Errorf("relative path: %v", err)
	}

	for arg, want := range map[string]error{"": errNoSuchTarget, "no-such-id": errNoSuchTarget, clone: errOutsideWork, ws: errOutsideWork} {
		if _, err := resolveTarget(context.Background(), home, ws, arg); !errors.Is(err, want) {
			t.Errorf("%q: %v, want %v", arg, err, want)
		}
	}
	if _, err := resolveTarget(context.Background(), home, ws, damaged); diag.ExitCode(err) != diag.SnapshotUnreadable.Code {
		t.Errorf("damaged: %v", err)
	}
}
