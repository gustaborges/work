package staging

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func staged(t *testing.T, files map[string]string) *Stage {
	t.Helper()
	s := &Stage{Dir: t.TempDir()}
	for rel, content := range files {
		path := filepath.Join(s.Dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func incorporate(t *testing.T, s *Stage, work string, owned map[string]string) (map[string]string, error) {
	t.Helper()
	plan, err := Build(s.Dir, work, owned)
	if err != nil {
		return nil, err
	}
	applied, err := plan.ApplyContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := applied.Commit(); err != nil {
		t.Fatal(err)
	}
	return applied.Written, nil
}

func TestPlace(t *testing.T) {
	work := t.TempDir()
	s := staged(t, map[string]string{"a.md": "a", "context/b.md": "b"})
	if err := s.Place("context/comments"); err != nil {
		t.Fatal(err)
	}
	written, err := incorporate(t, s, work, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"context/comments/a.md", "context/comments/context/b.md"} {
		if written[rel] == "" {
			t.Errorf("%s was not written: %v", rel, written)
		}
	}

	// The Importer may replace its own file at the destination.
	s = staged(t, map[string]string{"a.md": "changed"})
	if err := s.Place("context/comments"); err != nil {
		t.Fatal(err)
	}
	if _, err := incorporate(t, s, work, written); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(work, "context", "comments", "a.md")); string(got) != "changed" {
		t.Errorf("a.md = %q", got)
	}

	// Anyone else's file at the destination still refuses the whole output.
	s = staged(t, map[string]string{"a.md": "other"})
	if err := s.Place("context/comments"); err != nil {
		t.Fatal(err)
	}
	var refusal *Refusal
	if _, err := incorporate(t, s, work, nil); !errors.As(err, &refusal) || refusal.Reason != Exists {
		t.Errorf("collision = %v", err)
	}
}

func TestPlaceKeepsReservedPaths(t *testing.T) {
	s := staged(t, map[string]string{"x": "x"})
	if err := s.Place("worktree/sub"); err != nil {
		t.Fatal(err)
	}
	var refusal *Refusal
	if _, err := incorporate(t, s, t.TempDir(), nil); !errors.As(err, &refusal) || refusal.Reason != ReservedPath {
		t.Errorf("reserved = %v", err)
	}
	for _, into := range []string{"..", "../x", "/x", "."} {
		if err := staged(t, map[string]string{"x": "x"}).Place(into); err == nil {
			t.Errorf("Place(%q) succeeded", into)
		}
	}
}

func TestPlaceNothing(t *testing.T) {
	s := staged(t, nil)
	if err := s.Place("context"); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(s.Dir); len(entries) != 0 {
		t.Errorf("an empty stage grew: %v", entries)
	}
}
