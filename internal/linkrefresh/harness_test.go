package linkrefresh

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/tests/fixtures/installfx"
	fixtures "github.com/gustaborges/work/tests/fixtures/plugins"
)

const prKey = "scm.pull_request"

var now = time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)

type harness struct {
	t      *testing.T
	home   workhome.Home
	reg    *registry.Registry
	ws     string
	script string
	log    string
}

// newHarness installs the refresh-suite fixture. only limits the registry to
// the named Linkers.
func newHarness(t *testing.T, only ...string) *harness {
	t.Helper()
	home := workhome.At(filepath.Join(t.TempDir(), "dotwork"))
	if err := home.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	installfx.InstallAs(t, home, "suite", fixtures.Prepare(t, "refresh-suite"), true)
	snapshot, err := adminstate.Read(context.Background(), home)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, home: home, reg: snapshot.Registry, ws: t.TempDir(),
		script: filepath.Join(t.TempDir(), "script.json"), log: filepath.Join(t.TempDir(), "launches.log")}
	if len(only) > 0 {
		h.reg.Components = slices.DeleteFunc(h.reg.Components, func(c registry.Component) bool { return !slices.Contains(only, c.Name) })
	}
	t.Setenv("WORK_FIXTURE_SCRIPT", h.script)
	t.Setenv("WORK_FIXTURE_LOG", h.log)
	h.answer(map[string]any{})
	return h
}

// answer writes what each Linker replies: role -> script.
func (h *harness) answer(script map[string]any) {
	h.t.Helper()
	b, err := json.Marshal(script)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(h.script, b, 0o644); err != nil {
		h.t.Fatal(err)
	}
}

// branches builds a role's script from per-branch answers.
func branches(answers map[string]any) map[string]any { return map[string]any{"branches": answers} }

func found(url, label, status string) map[string]any {
	return map[string]any{"value": url, "label": label, "status": map[string]any{"text": status, "tone": "success"}}
}

// work creates an active Work whose branch is name.
func (h *harness) work(name string, edit ...func(*work.State)) workcontext.Context {
	h.t.Helper()
	dir := filepath.Join(h.ws, "in-progress", name)
	if err := os.MkdirAll(filepath.Join(dir, "worktree"), 0o755); err != nil {
		h.t.Fatal(err)
	}
	s := &work.State{
		Work: work.WorkSection{ID: "id-" + name, Slug: name, Status: work.StatusInProgress, StartMode: work.StartModeNew,
			Starter: "local-path-starter", Branch: name, BaseBranch: "main", BranchConvention: "freeform",
			CreatedAt: "2026-02-03T04:05:06Z", LastAccessedAt: "2026-02-03T04:05:06Z"},
		Meta: map[string]any{}, Links: map[string]string{},
	}
	for _, e := range edit {
		e(s)
	}
	if err := work.Write(filepath.Join(dir, "work-state.json"), s); err != nil {
		h.t.Fatal(err)
	}
	c, err := workcontext.Read(dir)
	if err != nil {
		h.t.Fatal(err)
	}
	return c
}

func (h *harness) works(n int) []workcontext.Context {
	out := make([]workcontext.Context, n)
	for i := range out {
		out[i] = h.work(fmt.Sprintf("w%02d", i))
	}
	return out
}

func (h *harness) read(c workcontext.Context) *work.State {
	h.t.Helper()
	s, err := work.Read(c.SnapshotPath)
	if err != nil {
		h.t.Fatal(err)
	}
	return s
}

func (h *harness) plan(works ...workcontext.Context) Plan {
	return NewPlan(Params{Registry: h.reg, Works: works, Now: func() time.Time { return now }})
}

type run struct {
	report   Report
	err      error
	results  []Result
	warnings []diag.Warning
	started  []string
}

func (h *harness) run(ctx context.Context, plan Plan) run {
	var r run
	r.report, r.err = Run(ctx, plan, Options{
		Home: h.home, LockWait: 5 * time.Second, Now: func() time.Time { return now },
		Running: func(c string) { r.started = append(r.started, c) },
		Done:    func(res Result) { r.results = append(r.results, res) },
		Warn:    func(w diag.Warning) { r.warnings = append(r.warnings, w) },
	})
	return r
}

type launch struct {
	Role  string
	Stdin struct {
		Items []struct {
			ID         string
			Value      string
			MayReplace bool `json:"may_replace"`
			Inputs     map[string]any
		}
	}
}

func (h *harness) launches() []launch {
	h.t.Helper()
	f, err := os.Open(h.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		h.t.Fatal(err)
	}
	defer f.Close()
	var out []launch
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var l launch
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			h.t.Fatal(err)
		}
		out = append(out, l)
	}
	return out
}

func waitFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never appeared", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
