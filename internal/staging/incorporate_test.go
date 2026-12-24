package staging

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
)

func TestAppliedRetainsUndoAndTerminalState(t *testing.T) {
	stage, dest := t.TempDir(), t.TempDir()
	write(t, dest, "notes/old", "old")
	write(t, stage, "notes/new", "new")
	before := treeHash(t, dest)
	p, err := Build(stage, dest, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.ApplyContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if a.Created != 1 {
		t.Fatal(a.Created)
	}
	if err := a.Rollback(); err != nil {
		t.Fatal(err)
	}
	if treeHash(t, dest) != before {
		t.Fatal("rollback changed preexisting tree")
	}
	if err := a.Rollback(); err != nil {
		t.Fatal(err)
	}
	a, err = p.ApplyContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := a.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := a.Rollback(); err == nil {
		t.Fatal("rollback after commit accepted")
	}
}

func TestApplyCancelledAndFailedUndo(t *testing.T) {
	stage, dest := t.TempDir(), t.TempDir()
	write(t, stage, "a/file", "data")
	p, _ := Build(stage, dest, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a, err := p.ApplyContext(ctx)
	if err == nil {
		t.Fatal("cancel accepted")
	}
	if err := a.Rollback(); err != nil {
		t.Fatal(err)
	}
	a, err = p.ApplyContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// An independent entry prevents deleting our directory. Retain it for retry.
	write(t, dest, "a/foreign", "keep")
	if err := a.Rollback(); err == nil {
		t.Fatal("lost removal failure")
	}
	if len(a.Unresolved()) != 1 {
		t.Fatal(a.Unresolved())
	}
	os.Remove(filepath.Join(dest, "a/foreign"))
	if err := a.Rollback(); err != nil {
		t.Fatal(err)
	}
}

func TestApplyRejectsChangedDestination(t *testing.T) {
	stage, dest := t.TempDir(), t.TempDir()
	write(t, stage, "a/file", "data")
	os.Mkdir(filepath.Join(dest, "a"), 0755)
	p, _ := Build(stage, dest, nil)
	os.Rename(filepath.Join(dest, "a"), filepath.Join(dest, "old"))
	os.Mkdir(filepath.Join(dest, "a"), 0755)
	a, err := p.ApplyContext(context.Background())
	if err == nil {
		t.Fatal("changed ancestor accepted")
	}
	a.Rollback()
}

// Cancelling on a deterministic context check exercises the bounded copy loop
// after exclusive destination creation, without scheduling or timing races.
type copyCancel struct {
	context.Context
	calls  int
	cancel context.CancelFunc
}

func (c *copyCancel) Err() error {
	c.calls++
	if c.calls == 4 {
		c.cancel()
	}
	return c.Context.Err()
}
func TestCancellationDuringCopy(t *testing.T) {
	stage, dest := t.TempDir(), t.TempDir()
	write(t, stage, "large", string(make([]byte, 256*1024)))
	p, _ := Build(stage, dest, nil)
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &copyCancel{Context: base, cancel: cancel}
	a, err := p.ApplyContext(ctx)
	if err == nil || a.Created != 1 {
		t.Fatal(a, err)
	}
	if err := a.Rollback(); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dest)
	if len(entries) != 0 {
		t.Fatal(entries)
	}
}

func TestRollbackPreservesReplacedEntry(t *testing.T) {
	stage, dest := t.TempDir(), t.TempDir()
	write(t, stage, "file", "ours")
	p, _ := Build(stage, dest, nil)
	a, err := p.ApplyContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dest, "file"), filepath.Join(dest, "moved")); err != nil {
		t.Fatal(err)
	}
	write(t, dest, "file", "foreign")
	if err := a.Rollback(); err == nil {
		t.Fatal("replacement was not reported")
	}
	data, _ := os.ReadFile(filepath.Join(dest, "file"))
	if string(data) != "foreign" {
		t.Fatal("removed replacement")
	}
}

func replacement(t *testing.T) (dest string, plan Plan) {
	t.Helper()
	stage, dest := t.TempDir(), t.TempDir()
	write(t, dest, "notes/a", "old a")
	write(t, dest, "notes/.work-backup-1", "left by a killed run")
	write(t, stage, "notes/a", "new a")
	write(t, stage, "notes/b", "new b")
	if err := os.Chmod(filepath.Join(dest, "notes", "a"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := Build(stage, dest, map[string]string{"notes/a": sum("old a")})
	if err != nil {
		t.Fatal(err)
	}
	return dest, plan
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wantNames(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, names) {
		t.Errorf("%s holds %v, want %v", dir, got, names)
	}
}

func TestReplaceCommits(t *testing.T) {
	dest, plan := replacement(t)
	a, err := plan.ApplyContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if a.Created != 1 || a.Replaced != 1 || !maps.Equal(a.Written, map[string]string{"notes/a": sum("new a"), "notes/b": sum("new b")}) {
		t.Fatal(a.Created, a.Replaced, a.Written)
	}
	if err := a.Commit(); err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(dest, "notes")
	wantNames(t, notes, ".work-backup-1", "a", "b")
	if got := content(t, filepath.Join(notes, "a")); got != "new a" {
		t.Error(got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(notes, "a"))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Error("permission bits not kept", info.Mode(), err)
		}
	}
}

func TestReplaceRollsBack(t *testing.T) {
	_, plan := replacement(t)
	for n := range len(plan.Items) + 1 {
		t.Run("fail at "+strconv.Itoa(n), func(t *testing.T) {
			dest, plan := replacement(t)
			before := treeHash(t, dest)
			t.Setenv("WORK_FAIL_AT", "incorporate:"+strconv.Itoa(n))
			a, err := plan.ApplyContext(context.Background())
			if (err == nil) != (n == len(plan.Items)) {
				t.Fatal(err)
			}
			if err := a.Rollback(); err != nil {
				t.Fatal(err)
			}
			if treeHash(t, dest) != before {
				t.Error("the Work directory changed")
			}
		})
	}
}

func TestReplaceRollbackKeepsOriginalWhenDestinationWasTaken(t *testing.T) {
	dest, plan := replacement(t)
	a, err := plan.ApplyContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dest, "notes", "a")
	if err := os.Rename(target, filepath.Join(dest, "moved")); err != nil {
		t.Fatal(err)
	}
	write(t, dest, "notes/a", "foreign")
	if err := a.Rollback(); err == nil {
		t.Fatal("foreign file not reported")
	}
	if got := content(t, target); got != "foreign" {
		t.Error(got)
	}
	if !slices.Equal(a.Unresolved(), []string{target}) {
		t.Fatal(a.Unresolved())
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := a.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := content(t, target); got != "old a" {
		t.Error(got)
	}
}
