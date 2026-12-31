package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/reconcile"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/tests/fixtures/installfx"
)

func linkContext(t *testing.T) (workhome.Home, string, *work.State) {
	t.Helper()
	home := workhome.At(filepath.Join(t.TempDir(), "home"))
	t.Setenv("WORK_HOME", home.Root())
	reg := installfx.Reg(nil, registry.Component{Provider: installfx.P("manual"), Name: "linker", Role: plugin.RoleLinker, Key: "scm.pull_request", Runtime: "missing-runtime", Entrypoint: "does-not-exist", Manual: &plugin.Manual{DisplayName: "PR"}, Inputs: []string{"meta:missing.discovery"}})
	if err := registry.Save(home.RegistryFile(), reg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "in-progress", "repo_branch")
	os.MkdirAll(dir, 0755)
	s := &work.State{Work: work.WorkSection{ID: "opaque-id", Status: "in-progress", StartMode: "contribution", Starter: "test", Branch: "branch", BaseBranch: "main", CreatedAt: "2026-01-01T00:00:00Z", LastAccessedAt: "2026-01-02T00:00:00Z"}, Links: map[string]string{"other.link": "untouched", "scm.pull_request": "starter"}, Meta: map[string]any{"test.number": float64(7)}}
	path := filepath.Join(dir, "work-state.json")
	if err := work.Write(path, s); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return home, path, s
}
func TestLinkDirectExactReceiptAndProvenance(t *testing.T) {
	home, path, before := linkContext(t)
	value := " exact $;\n\t\x1btext "
	cmd := newRootCmd()
	var out, ui bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&ui)
	cmd.SetArgs([]string{"link", "manual@m/linker", "--", value})
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if out.String() != "work: linked PR "+pluginadmin.SafeText(value)+"\n" || ui.Len() != 0 {
		t.Fatal(out.String(), ui.String())
	}
	after, err := work.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.Links["scm.pull_request"] != value || after.Links["other.link"] != "untouched" || !reflect.DeepEqual(before.Work, after.Work) || !reflect.DeepEqual(before.Meta, after.Meta) {
		t.Fatal(after)
	}
	db, err := projection.Open(home.DBFile())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ps, err := db.Provenance("opaque-id")
	if err != nil || len(ps) != 1 || ps[0].SourceOperation != "link" || ps[0].SourceComponent != "manual@m/linker" {
		t.Fatal(ps, err)
	}
	row, found, err := db.Get("opaque-id")
	if err != nil || !found || row.LastAccessedAt != before.Work.LastAccessedAt {
		t.Fatal(row, err)
	}
}

func TestLinkKeepsConfiguredWorkspacePaths(t *testing.T) {
	for _, test := range []struct {
		name                string
		existing, elsewhere bool
	}{
		{name: "new row"},
		{name: "reconciled row", existing: true},
		{name: "different workspace", elsewhere: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			home, snapshot, state := linkContext(t)
			dir := filepath.Dir(snapshot)
			root := filepath.Dir(filepath.Dir(dir))
			configured := filepath.Join(t.TempDir(), "workspace")
			if test.elsewhere {
				// The same basename is not evidence that this Work lives there.
				root = t.TempDir()
				if err := os.MkdirAll(filepath.Join(root, "in-progress", filepath.Base(dir)), 0755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(root, configured); err != nil {
				t.Skipf("directory symlink unavailable: %v", err)
			}
			cfg := config.Default()
			cfg.Workspace = configured
			if err := config.Save(home.ConfigFile(), cfg); err != nil {
				t.Fatal(err)
			}
			if test.existing {
				if report, err := reconcile.Rebuild(configured, home.DBFile()); err != nil || report.Indexed != 1 {
					t.Fatalf("rebuild: %+v, %v", report, err)
				}
			}
			cmd := newRootCmd()
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetArgs([]string{"link", "manual@m/linker", "replacement"})
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			db, err := projection.Open(home.DBFile())
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			want := filepath.Join(configured, "in-progress", filepath.Base(dir))
			if test.elsewhere {
				want, err = filepath.EvalSymlinks(dir)
				if err != nil {
					t.Fatal(err)
				}
			}
			got, found, err := db.Get(state.Work.ID)
			if err != nil || !found || got != reconcile.SnapshotRow(state, want) {
				t.Fatalf("indexed row: %+v, found=%v, err=%v, want directory %q", got, found, err, want)
			}
			entries, err := db.Provenance(state.Work.ID)
			if err != nil || len(entries) != 1 || entries[0].SourceOperation != "link" {
				t.Fatal(entries, err)
			}
		})
	}
}

func TestLinkAutomationUsageNeverMutates(t *testing.T) {
	_, path, _ := linkContext(t)
	before, _ := os.ReadFile(path)
	for _, args := range [][]string{{"link"}, {"link", "manual@m/linker"}, {"link", "manual@m/linker", ""}, {"link", "manual@m/linker", "value", "--json=false"}, {"link", "manual@m/linker", "value", "extra"}, {"link", "manual@m/linker", "value", "--yes"}} {
		root := newRootCmd()
		root.SetArgs(args)
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&out)
		err := root.Execute()
		if diag.ExitCode(err) != 2 || strings.Contains(out.String(), "linked") {
			t.Fatal(args, err, out.String())
		}
		after, _ := os.ReadFile(path)
		if string(after) != string(before) {
			t.Fatal("usage mutated snapshot")
		}
	}
}

func TestLinkSelectedRowPreservesOtherRowsAndProvenance(t *testing.T) {
	home, path, _ := linkContext(t)
	db, err := projection.Open(home.DBFile())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	other := projection.Work{ID: "unrelated", DirPath: "unrelated-dir", SnapshotPath: "unrelated-snapshot", LastAccessedAt: "2026-01-01T00:00:00Z"}
	otherSource := projection.Provenance{WorkID: other.ID, Section: "links", Key: "other.link", SourceComponent: "a/source", SourceOperation: "start", RecordedAt: "2026-01-01T00:00:00Z"}
	if err := db.UpsertWithProvenance(other, []projection.Provenance{otherSource}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"link", "manual@m/linker", "value"}, {"link", "manual@m/linker", "replacement"}} {
		cmd := newRootCmd()
		cmd.SetArgs(args)
		cmd.SetOut(&bytes.Buffer{})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
	}
	row, found, err := db.Get(other.ID)
	if err != nil || !found || row != other {
		t.Fatal(row, err)
	}
	ps, err := db.Provenance(other.ID)
	if err != nil || len(ps) != 1 || ps[0] != otherSource {
		t.Fatal(ps, err)
	}
	ps, err = db.Provenance("opaque-id")
	if err != nil || len(ps) != 1 || ps[0].SourceOperation != "link" {
		t.Fatal(ps, err)
	}
	s, _ := work.Read(path)
	if s.Links["scm.pull_request"] != "replacement" {
		t.Fatal(s)
	}
}

func TestLinkIndexFailureIsCommittedSuccess(t *testing.T) {
	home, path, _ := linkContext(t)
	if err := os.WriteFile(home.DBFile(), []byte("corrupt index"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORK_DEBUG", "1")
	root := newRootCmd()
	var out, ui bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&ui)
	root.SetArgs([]string{"link", "manual@m/linker", "secret-value"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "work: linked") || !strings.Contains(ui.String(), "provenance") || strings.Contains(ui.String(), "secret-value") {
		t.Fatal(out.String(), ui.String())
	}
	s, _ := work.Read(path)
	if s.Links["scm.pull_request"] != "secret-value" {
		t.Fatal(s)
	}
}
