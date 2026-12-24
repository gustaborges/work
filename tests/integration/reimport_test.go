package integration

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gustaborges/work/internal/work"
)

// Quickstart steps 1-6 of re-importing: refresh, edit protection, recreation and
// a file of the user's own.
func TestReimportOwnFiles(t *testing.T) {
	const importer = "manual-suite@manual/importer"
	h := newF6Harness(t)
	h.run(t, h.dir, 0, "link", "manual-suite@manual/linker", "https://example.test/pr/1")
	source := filepath.Join(h.root, "upstream")
	h.env = append(h.env, "WORK_FIXTURE_MODE=importer-tree", "WORK_FIXTURE_TREE="+source)

	put := func(root, rel, content string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wantFile := func(rel, want string) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(h.dir, filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q (%v), want %q", rel, got, err, want)
		}
	}
	succeed := func(tail string) {
		t.Helper()
		out, ui := h.run(t, h.dir, 0, "import", importer)
		if want := "work: imported " + h.id + " " + importer + " " + tail + "\n"; out != want {
			t.Fatalf("stdout %q, want %q (%s)", out, want, ui)
		}
	}
	refuse := func(message string) {
		t.Helper()
		out, ui := h.run(t, h.dir, 47, "import", importer)
		if out != "" || !strings.Contains(ui, message) {
			t.Fatal(out, ui)
		}
	}

	put(source, "review/comments.md", "first")
	succeed("2")
	st, err := work.Read(filepath.Join(h.dir, "work-state.json"))
	if err != nil || len(st.Imports) != 1 || st.Imports["review/comments.md"].Importer != importer {
		t.Fatal(st, err)
	}
	succeed("0")

	put(source, "review/comments.md", "second")
	put(source, "review/more.md", "more")
	succeed("1 replaced 1")
	wantFile("review/comments.md", "second")
	wantFile("review/more.md", "more")

	put(h.dir, "review/comments.md", "my notes")
	put(source, "review/more.md", "more, updated")
	refuse(`"review/comments.md" was changed since it was imported`)
	wantFile("review/comments.md", "my notes")
	wantFile("review/more.md", "more")

	if err := os.Remove(filepath.Join(h.dir, "review", "comments.md")); err != nil {
		t.Fatal(err)
	}
	succeed("1 replaced 1")
	wantFile("review/comments.md", "second")

	put(h.dir, "review/mine.md", "mine")
	put(source, "review/mine.md", "theirs")
	refuse(`"review/mine.md" already exists`)
	wantFile("review/mine.md", "mine")

	err = filepath.WalkDir(h.dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasPrefix(d.Name(), ".work-backup-") {
			t.Error("backup left behind:", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
