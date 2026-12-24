package extension

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/ipc"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/staging"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/tests/fixtures/installfx"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func importParams(t *testing.T) ImportParams {
	p := publication(t)
	c := p.Component
	c.Role = plugin.RoleImporter
	c.Key = ""
	c.Name = "importer"
	c.Inputs = nil
	return ImportParams{Home: p.Home, Expected: p.Expected, Component: c, Reload: func() (*registry.Registry, error) {
		return installfx.Reg(nil, c), nil
	}, invoke: func(_ context.Context, _ ipc.Target, in ipc.ImporterInput) (ipc.Result, error) {
		if err := os.Mkdir(filepath.Join(in.OutputDir, "notes"), 0755); err != nil {
			t.Fatal(err)
		}
		return ipc.Result{Exited: true}, os.WriteFile(filepath.Join(in.OutputDir, "notes", "file"), []byte("data"), 0600)
	}}
}

func TestImportOneCommitAndFailures(t *testing.T) {
	for _, mode := range []string{"ok", "empty", "launch", "exit", "response", "refusal", "apply", "cleanup", "cancel", "provider"} {
		t.Run(mode, func(t *testing.T) {
			p := importParams(t)
			before, _ := os.ReadFile(p.Expected.SnapshotPath)
			var stage string
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			want := 0
			switch mode {
			case "launch":
				want = 44
				p.invoke = func(context.Context, ipc.Target, ipc.ImporterInput) (ipc.Result, error) {
					return ipc.Result{}, errors.New("launch")
				}
			case "exit":
				want = 45
				p.invoke = func(context.Context, ipc.Target, ipc.ImporterInput) (ipc.Result, error) {
					return ipc.Result{Exited: true, ExitCode: 1}, errors.New("exit")
				}
			case "response":
				want = 46
				p.invoke = func(context.Context, ipc.Target, ipc.ImporterInput) (ipc.Result, error) {
					return ipc.Result{Exited: true}, ipc.ErrInvalidResponse
				}
			case "empty":
				p.invoke = func(context.Context, ipc.Target, ipc.ImporterInput) (ipc.Result, error) {
					return ipc.Result{Exited: true}, nil
				}
			case "refusal":
				want = 47
				os.Mkdir(filepath.Join(p.Expected.WorkDir, "notes"), 0755)
				os.WriteFile(filepath.Join(p.Expected.WorkDir, "notes", "file"), []byte("old"), 0600)
			case "apply":
				want = 48
				t.Setenv("WORK_FAIL_AT", "incorporate:1")
			case "cleanup":
				want = 49
				p.remove = func(s *staging.Stage) error { s.Remove(); return errors.New("remove") }
			case "cancel":
				want = 20
				p.beforeCommit = cancel
			case "provider":
				want = 39
				calls := 0
				reload := p.Reload
				p.Reload = func() (*registry.Registry, error) {
					calls++
					if calls > 1 {
						return &registry.Registry{}, nil
					}
					return reload()
				}
			}
			invoke := p.invoke
			p.invoke = func(c context.Context, target ipc.Target, in ipc.ImporterInput) (ipc.Result, error) {
				stage = in.OutputDir
				return invoke(c, target, in)
			}
			result, err := ImportOne(ctx, p)
			if diag.ExitCode(err) != want {
				t.Fatal(result, err, want)
			}
			if want == 0 && mode == "ok" && result.Count != 2 {
				t.Fatal(result)
			}
			if _, err := os.Stat(stage); !os.IsNotExist(err) {
				t.Fatal("stage remains", stage, err)
			}
			after, _ := os.ReadFile(p.Expected.SnapshotPath)
			if recorded := mode == "ok"; recorded == (string(before) == string(after)) {
				t.Fatal("snapshot changed unexpectedly, or the import was not recorded", string(after))
			}
			if want != 0 && mode != "refusal" {
				if _, err := os.Stat(filepath.Join(p.Expected.WorkDir, "notes")); !os.IsNotExist(err) {
					t.Fatal("partial output remains")
				}
			}
		})
	}
}

// producing makes the Importer write exactly files into its stage.
func producing(t *testing.T, p *ImportParams, files map[string]string) {
	p.invoke = func(_ context.Context, _ ipc.Target, in ipc.ImporterInput) (ipc.Result, error) {
		for rel, content := range files {
			path := filepath.Join(in.OutputDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
		return ipc.Result{Exited: true}, nil
	}
}

func importOK(t *testing.T, p ImportParams, files map[string]string, added, replaced int) {
	t.Helper()
	producing(t, &p, files)
	result, err := ImportOne(context.Background(), p)
	if err != nil || result.Count != added || result.Replaced != replaced {
		t.Fatalf("added %d replaced %d err %v, want %d and %d", result.Count, result.Replaced, err, added, replaced)
	}
}

// named returns p running a different component of the same provider.
func named(p ImportParams, name string) ImportParams {
	c := p.Component
	c.Name = name
	p.Component = c
	p.Reload = func() (*registry.Registry, error) { return installfx.Reg(nil, c), nil }
	return p
}

func importRecords(t *testing.T, p ImportParams) map[string]work.ImportRecord {
	t.Helper()
	st, err := work.Read(p.Expected.SnapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	return st.Imports
}

func wantContent(t *testing.T, p ImportParams, rel, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(p.Expected.WorkDir, filepath.FromSlash(rel)))
	if err != nil || string(got) != want {
		t.Errorf("%s = %q (%v), want %q", rel, got, err, want)
	}
}

func contentHash(content string) string {
	h := sha256.Sum256([]byte(content))
	return hex.EncodeToString(h[:])
}

func TestImportOneRefreshesItsOwnFiles(t *testing.T) {
	p := importParams(t)
	importOK(t, p, map[string]string{"notes/a": "a1", "notes/b": "b1"}, 3, 0)
	first, _ := os.ReadFile(p.Expected.SnapshotPath)

	importOK(t, p, map[string]string{"notes/a": "a1", "notes/b": "b1"}, 0, 0)
	if again, _ := os.ReadFile(p.Expected.SnapshotPath); string(again) != string(first) {
		t.Error("an import that changed nothing rewrote the snapshot")
	}

	// b is no longer produced: it and its record stay.
	importOK(t, p, map[string]string{"notes/a": "a2", "notes/c": "c1"}, 1, 1)
	wantContent(t, p, "notes/a", "a2")
	wantContent(t, p, "notes/b", "b1")
	got := importRecords(t, p)
	if len(got) != 3 || got["notes/a"].SHA256 != contentHash("a2") || got["notes/b"].SHA256 != contentHash("b1") || got["notes/a"].Importer != p.Component.QualifiedName() {
		t.Fatal(got)
	}
}

func TestImportOneReplacesWhatAnAutomaticRunRecorded(t *testing.T) {
	p := importParams(t)
	c := p.Component
	c.On = []plugin.Subscription{{Event: StartFinalized}}
	p.Component = c
	p.Reload = func() (*registry.Registry, error) { return installfx.Reg(nil, c), nil }
	automatic := p
	automatic.Select = selectAutomatic
	importOK(t, automatic, map[string]string{"a": "1"}, 1, 0)
	importOK(t, p, map[string]string{"a": "2"}, 0, 1)
}

func TestImportOneOwnershipSurvivesAnUpdate(t *testing.T) {
	p := importParams(t)
	importOK(t, p, map[string]string{"a": "1"}, 1, 0)
	reload := p.Reload
	p.Reload = func() (*registry.Registry, error) {
		reg, err := reload()
		if err == nil {
			for i := range reg.Packages {
				reg.Packages[i].Version = "2"
				reg.Packages[i].Provenance.Revision = "sha256:next"
			}
		}
		return reg, err
	}
	importOK(t, p, map[string]string{"a": "2"}, 0, 1)
}

func TestImportOnePassesOwnershipOfARecreatedFile(t *testing.T) {
	p := importParams(t)
	other := named(p, "other")
	importOK(t, p, map[string]string{"a": "1"}, 1, 0)
	if err := os.Remove(filepath.Join(p.Expected.WorkDir, "a")); err != nil {
		t.Fatal(err)
	}
	importOK(t, other, map[string]string{"a": "theirs"}, 1, 0)
	if got := importRecords(t, p)["a"].Importer; got != other.Component.QualifiedName() {
		t.Fatal(got)
	}
	producing(t, &p, map[string]string{"a": "2"})
	if _, err := ImportOne(context.Background(), p); diag.ExitCode(err) != diag.ExtensionOutputRefused.Code {
		t.Fatal(err)
	}
	wantContent(t, p, "a", "theirs")
}

func TestImportOneKeepsOneOwnerAcrossLetterCase(t *testing.T) {
	p := importParams(t)
	other := named(p, "other")
	importOK(t, p, map[string]string{"File": "1"}, 1, 0)
	// Removed first so the second write also works on case-insensitive volumes.
	if err := os.Remove(filepath.Join(p.Expected.WorkDir, "File")); err != nil {
		t.Fatal(err)
	}
	importOK(t, other, map[string]string{"file": "2"}, 1, 0)
	got := importRecords(t, p)
	if len(got) != 1 || got["file"].Importer != other.Component.QualifiedName() {
		t.Fatal(got)
	}
}

func TestImportOneRefusesFilesItDoesNotOwn(t *testing.T) {
	refused := func(t *testing.T, p ImportParams, want string) {
		t.Helper()
		producing(t, &p, map[string]string{"0-new": "added", "a": "2"})
		before, _ := os.ReadFile(p.Expected.SnapshotPath)
		content, _ := os.ReadFile(filepath.Join(p.Expected.WorkDir, "a"))
		result, err := ImportOne(context.Background(), p)
		if diag.ExitCode(err) != diag.ExtensionOutputRefused.Code || !strings.Contains(err.Error(), want) || result.Count != 0 || result.Replaced != 0 {
			t.Fatal(result, err)
		}
		if after, _ := os.ReadFile(p.Expected.SnapshotPath); string(after) != string(before) {
			t.Error("the record changed")
		}
		wantContent(t, p, "a", string(content))
		if _, err := os.Lstat(filepath.Join(p.Expected.WorkDir, "0-new")); !os.IsNotExist(err) {
			t.Error("a new file was added by a refused run")
		}
	}
	t.Run("edited", func(t *testing.T) {
		p := importParams(t)
		importOK(t, p, map[string]string{"a": "1"}, 1, 0)
		if err := os.WriteFile(filepath.Join(p.Expected.WorkDir, "a"), []byte("my edit"), 0600); err != nil {
			t.Fatal(err)
		}
		refused(t, p, `"a" was changed since it was imported`)
	})
	t.Run("other Importer", func(t *testing.T) {
		p := importParams(t)
		importOK(t, p, map[string]string{"a": "1"}, 1, 0)
		refused(t, named(p, "other"), `"a" already exists`)
	})
	t.Run("re-added marketplace", func(t *testing.T) {
		p := importParams(t)
		importOK(t, p, map[string]string{"a": "1"}, 1, 0)
		reload := p.Reload
		p.Reload = func() (*registry.Registry, error) {
			reg, err := reload()
			if err == nil {
				for i := range reg.Packages {
					reg.Packages[i].Provenance.RegistrationID = strings.Repeat("f", 32)
				}
			}
			return reg, err
		}
		refused(t, p, `"a" already exists`)
	})
}

func TestImportOneFailureRestoresReplacedFiles(t *testing.T) {
	for _, mode := range []string{"apply", "snapshot", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			p := importParams(t)
			importOK(t, p, map[string]string{"a": "1"}, 1, 0)
			before, _ := os.ReadFile(p.Expected.SnapshotPath)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			want := diag.ExtensionPersistFailed
			switch mode {
			case "apply":
				t.Setenv("WORK_FAIL_AT", "incorporate:1")
			case "snapshot":
				// A directory in the snapshot's place makes its atomic replacement fail.
				p.beforeCommit = func() {
					if err := os.Remove(p.Expected.SnapshotPath); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(p.Expected.SnapshotPath, 0755); err != nil {
						t.Fatal(err)
					}
				}
			case "cancel":
				want = diag.Cancelled
				p.beforeCommit = cancel
			}
			producing(t, &p, map[string]string{"a": "2", "b": "new"})
			result, err := ImportOne(ctx, p)
			if diag.ExitCode(err) != want.Code || result.Count != 0 || result.Replaced != 0 {
				t.Fatal(result, err)
			}
			wantContent(t, p, "a", "1")
			entries, _ := os.ReadDir(p.Expected.WorkDir)
			for _, e := range entries {
				if e.Name() != "a" && e.Name() != "work-state.json" {
					t.Error("left behind:", e.Name())
				}
			}
			if mode != "snapshot" {
				if after, _ := os.ReadFile(p.Expected.SnapshotPath); string(after) != string(before) {
					t.Error("the record changed")
				}
			}
		})
	}
}

func TestImportOnePlacesOutput(t *testing.T) {
	p := importParams(t)
	c := p.Component
	c.Into = "context/declared"
	p.Component = c
	p.Reload = func() (*registry.Registry, error) { return installfx.Reg(nil, c), nil }

	p.Select = func(*registry.Registry, Subject, string) (registry.Component, bool, error) { return c, true, nil }
	importOK(t, p, map[string]string{"a": "1"}, 3, 0)
	wantContent(t, p, "context/declared/a", "1")

	p.Into = "asked"
	importOK(t, p, map[string]string{"a": "1"}, 2, 0)
	wantContent(t, p, "asked/a", "1")
}
