package skillinstall

import (
	"context"
	"os"
	"runtime"

	skills "github.com/gustaborges/work/ai-skills"
	"path/filepath"
	"testing"
)

func TestOwnership(t *testing.T) {
	root := t.TempDir()
	ds, err := testTargets(t, root)
	if err != nil {
		t.Fatal(err)
	}
	d := ds[0]
	if got := Inspect(d, "embedded"); got.State != "absent" {
		t.Fatal(got)
	}
	if err = os.MkdirAll(d.Path, 0755); err != nil {
		t.Fatal(err)
	}
	if got := Inspect(d, "embedded"); got.State != "foreign" {
		t.Fatal(got)
	}
	if err = os.WriteFile(filepath.Join(d.Path, ".work-skill.json"), []byte(`{"schema":99}`), 0644); err != nil {
		t.Fatal(err)
	}
	if got := Inspect(d, "embedded"); got.State != "foreign" {
		t.Fatal(got)
	}
}

func TestNonPortableNamesAreReplaceable(t *testing.T) {
	names := []string{"aux.md", "notes."}
	if runtime.GOOS != "windows" {
		names = append(names, "a:b")
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			ds, err := testTargets(t, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			ds = ds[:1]
			if out := Install(context.Background(), ds, false); out[0].Action != "installed" {
				t.Fatal(out)
			}
			extra := filepath.Join(ds[0].Path, name)
			if err = os.WriteFile(extra, []byte("x"), 0o644); err != nil {
				t.Skip("cannot create", name, err)
			}
			entries, err := os.ReadDir(ds[0].Path)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, entry := range entries {
				found = found || entry.Name() == name
			}
			if !found {
				t.Skip("filesystem normalized name", name)
			}
			digest, _ := skills.Digest(ds[0].Skill)
			if r := Inspect(ds[0], digest); r.State != "modified" || r.Error != "" || r.Actual != nil {
				t.Fatalf("%+v", r)
			}
			if out := Install(context.Background(), ds, false); out[0].Error != "skill-target-conflict" {
				t.Fatal(out)
			}
			if out := Install(context.Background(), ds, true); out[0].Action != "updated" || out[0].Error != "" {
				t.Fatal(out)
			}
			if _, err = os.Lstat(extra); !os.IsNotExist(err) {
				t.Fatal("forced install kept", name)
			}
			if err = os.Remove(filepath.Join(ds[0].Path, MarkerName)); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(extra, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			if r := Inspect(ds[0], digest); r.State != "foreign" || r.Error != "" || r.Actual != nil {
				t.Fatalf("%+v", r)
			}
		})
	}
}
