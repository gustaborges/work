package staging

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// write creates rel (slash-separated) under dir with content, making parents.
func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// treeHash summarises every path, type and file content under dir, so a test
// can prove a directory is byte-identical before and after.
func treeHash(t *testing.T, dir string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		h.Write([]byte(rel + "|" + d.Type().String() + "|"))
		if d.Type().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			h.Write(b)
		}
		h.Write([]byte("\n"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(h.Sum(nil))
}

func relOf(p Plan) []string {
	var out []string
	for _, it := range p.Items {
		out = append(out, it.Rel)
	}
	return out
}

func TestNewStageIsPrivateUniqueAndRemovable(t *testing.T) {
	if runtime.GOOS != "windows" {
		// macOS commonly supplies TMPDIR with a trailing separator.
		t.Setenv("TMPDIR", t.TempDir()+string(filepath.Separator))
	}

	a, err := NewStage()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewStage()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Remove()
	defer b.Remove()

	if a.Dir == b.Dir {
		t.Fatalf("two stages share %s", a.Dir)
	}
	if want := filepath.Clean(os.TempDir()); filepath.Dir(a.Dir) != want || !strings.HasPrefix(filepath.Base(a.Dir), "work-import-") {
		t.Errorf("stage %s is not under %s/work-import-*", a.Dir, want)
	}
	info, err := os.Stat(a.Dir)
	if err != nil || !info.IsDir() {
		t.Fatalf("stage missing: %v", err)
	}
	if entries, _ := os.ReadDir(a.Dir); len(entries) != 0 {
		t.Errorf("stage not empty: %v", entries)
	}
	if info.Mode().Perm()&0o077 != 0 && filepath.Separator == '/' {
		t.Errorf("stage mode = %v, want 0700", info.Mode().Perm())
	}
	write(t, a.Dir, "x/y.txt", "y")
	if err := a.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.Dir); !os.IsNotExist(err) {
		t.Errorf("stage still exists after Remove: %v", err)
	}
	if err := a.Remove(); err != nil {
		t.Errorf("second Remove: %v", err)
	}
}

func TestBuildCleanPathListsDirectoriesBeforeFiles(t *testing.T) {
	stage, work := t.TempDir(), t.TempDir()
	write(t, stage, "notes/context.md", "c")
	write(t, stage, "a.txt", "a")
	write(t, stage, "notes/deep/x.md", "x")
	before := treeHash(t, work)

	plan, err := Build(stage, work, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := []string{"notes", "notes/deep", "a.txt", "notes/context.md", "notes/deep/x.md"}
	if got := relOf(plan); !slices.Equal(got, want) {
		t.Errorf("items = %v, want %v", got, want)
	}
	if treeHash(t, work) != before {
		t.Error("Build modified the Work directory")
	}
	if plan.Items[0].Dest != filepath.Join(work, "notes") {
		t.Errorf("dest = %s", plan.Items[0].Dest)
	}
}

func TestBuildEmptyStageIsAnEmptyPlan(t *testing.T) {
	plan, err := Build(t.TempDir(), t.TempDir(), nil)
	if err != nil || len(plan.Items) != 0 {
		t.Fatalf("plan = %+v, err = %v", plan, err)
	}
}

func TestBuildMergesIntoExistingDirectoryWhenNothingCollides(t *testing.T) {
	stage, work := t.TempDir(), t.TempDir()
	write(t, work, "notes/old.md", "old")
	write(t, stage, "notes/new.md", "new")

	plan, err := Build(stage, work, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	n, err := plan.Incorporate()
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("created = %d, want 1 (the directory already existed)", n)
	}
	for _, rel := range []string{"notes/old.md", "notes/new.md"} {
		if _, err := os.Stat(filepath.Join(work, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s: %v", rel, err)
		}
	}
}

func TestIncorporateCreatesTreeAndPreservesRelativePaths(t *testing.T) {
	stage, work := t.TempDir(), t.TempDir()
	write(t, stage, "notes/context.md", "hello")
	write(t, stage, "notes/deep/x.md", "deep")

	plan, err := Build(stage, work, nil)
	if err != nil {
		t.Fatal(err)
	}
	n, err := plan.Incorporate()
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Errorf("created = %d, want 4 (2 dirs + 2 files)", n)
	}
	for rel, want := range map[string]string{"notes/context.md": "hello", "notes/deep/x.md": "deep"} {
		got, err := os.ReadFile(filepath.Join(work, filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v", rel, got, err)
		}
	}
	// Copy, not move: the stage is untouched and can be removed on its own.
	if _, err := os.Stat(filepath.Join(stage, "notes", "context.md")); err != nil {
		t.Errorf("stage file gone after incorporation: %v", err)
	}
}

func TestIncorporateEmptyPlanCreatesNothing(t *testing.T) {
	n, err := Plan{}.Incorporate()
	if n != 0 || err != nil {
		t.Errorf("n=%d err=%v", n, err)
	}
}

func TestNewStageIgnoresPreexistingWorkParent(t *testing.T) {
	for _, kind := range []string{"directory", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			temp := t.TempDir()
			// Go uses TMPDIR on Unix and TMP/TEMP on Windows.
			t.Setenv("TMPDIR", temp)
			t.Setenv("TMP", temp)
			t.Setenv("TEMP", temp)
			parent := filepath.Join(temp, "work")
			if kind == "symlink" {
				if runtime.GOOS == "windows" {
					t.Skip("symlink privileges vary on Windows")
				}
				if err := os.Symlink(t.TempDir(), parent); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Mkdir(parent, 0o777); err != nil {
				t.Fatal(err)
			}
			s, err := NewStage()
			if err != nil {
				t.Fatal(err)
			}
			defer s.Remove()
			if filepath.Dir(s.Dir) != temp {
				t.Fatalf("stage redirected to %s", s.Dir)
			}
			if entries, err := os.ReadDir(parent); err != nil || len(entries) != 0 {
				t.Fatalf("old parent used: %v, %v", entries, err)
			}
		})
	}
}

func TestNativeCaseDistinctDirectories(t *testing.T) {
	stage, dest := t.TempDir(), t.TempDir()
	write(t, stage, "Notes/a", "a")
	write(t, stage, "notes/b", "b")
	entries, _ := os.ReadDir(stage)
	p, err := Build(stage, dest, nil)
	if err != nil {
		t.Fatal(err)
	}
	n, err := p.Incorporate()
	if len(entries) == 2 {
		if err != nil || n != 4 {
			t.Fatal(n, err)
		}
	} else if err != nil {
		t.Fatal(err)
	}
}

func TestPreflightMixedCollisionIsReadOnly(t *testing.T) {
	stage, dest := t.TempDir(), t.TempDir()
	write(t, stage, "a/clean", "new")
	write(t, stage, "z/collision", "new")
	write(t, dest, "z/collision", "old")
	before := treeHash(t, dest)
	if _, err := Build(stage, dest, nil); err == nil {
		t.Fatal("mixed collision accepted")
	}
	if treeHash(t, dest) != before {
		t.Fatal("preflight wrote output")
	}
}

func sum(content string) string {
	h := sha256.Sum256([]byte(content))
	return hex.EncodeToString(h[:])
}

func TestBuildClassifiesOwnedFiles(t *testing.T) {
	stage, work := t.TempDir(), t.TempDir()
	write(t, work, "notes/changed", "old")
	write(t, work, "notes/same", "same")
	write(t, stage, "notes/changed", "new")
	write(t, stage, "notes/same", "same")
	write(t, stage, "notes/added", "added")
	owned := map[string]string{"notes/changed": sum("old"), "notes/same": sum("same"), "notes/gone": sum("x")}

	plan, err := Build(stage, work, owned)
	if err != nil {
		t.Fatal(err)
	}
	if got := relOf(plan); !slices.Equal(got, []string{"notes", "notes/added", "notes/changed"}) {
		t.Fatal(got)
	}
	if plan.Items[1].Replaces != "" || plan.Items[2].Replaces != sum("old") {
		t.Fatal(plan.Items)
	}

	for name, tc := range map[string]struct {
		owned  map[string]string
		reason RefusalReason
	}{
		"edited":            {map[string]string{"notes/changed": sum("before the edit")}, Modified},
		"unrecorded":        {nil, Exists},
		"recorded elsewise": {map[string]string{"notes/Changed": sum("old")}, Exists},
	} {
		t.Run(name, func(t *testing.T) {
			o := map[string]string{"notes/same": sum("same")}
			maps.Copy(o, tc.owned)
			_, err := Build(stage, work, o)
			wantRefusal(t, err, "notes/changed", tc.reason)
		})
	}
}
