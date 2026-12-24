package linkrefresh

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/extension"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
)

func TestRunDiscoversAndRecordsProvenance(t *testing.T) {
	h := newHarness(t, "linker")
	c := h.work("a")
	h.answer(map[string]any{"linker": branches(map[string]any{"a": found(link, "#1", "open")})})
	var entries []projection.Provenance
	_, err := Run(context.Background(), h.plan(c), Options{Home: h.home, LockWait: time.Second, Now: func() time.Time { return now },
		Record: func(_ workcontext.Context, e projection.Provenance) error { entries = append(entries, e); return nil }})
	if err != nil {
		t.Fatal(err)
	}
	s := h.read(c)
	d := s.LinkDetails[prKey]
	if s.Links[prKey] != link || d.Label != "#1" || d.Status.Text != "open" || d.CheckedAt != "2026-12-23T20:00:00Z" || d.Pinned {
		t.Errorf("links = %v, details = %+v", s.Links, d)
	}
	if len(entries) != 1 || entries[0].SourceOperation != "discover" || entries[0].SourceComponent != "refresh-suite@suite/linker" {
		t.Errorf("provenance = %+v", entries)
	}
}

func TestRunStartsEachLinkerOncePerTwentyItems(t *testing.T) {
	h := newHarness(t)
	r := h.run(context.Background(), h.plan(h.works(21)...))
	if r.err != nil || r.report.Failed || len(r.results) != 21 {
		t.Fatalf("err = %v, failed = %v, results = %d", r.err, r.report.Failed, len(r.results))
	}
	items := map[string][]int{}
	for _, l := range h.launches() {
		items[l.Role] = append(items[l.Role], len(l.Stdin.Items))
	}
	for role, sizes := range items {
		if len(sizes) != 2 || sizes[0]+sizes[1] != 21 || max(sizes[0], sizes[1]) != 20 {
			t.Errorf("%s ran with %v items", role, sizes)
		}
	}
}

func TestRunFirstLinkerByNameWinsAndWarns(t *testing.T) {
	h := newHarness(t)
	c := h.work("a")
	h.answer(map[string]any{
		"linker":  branches(map[string]any{"a": found("https://example.test/pr/1", "#1", "open")}),
		"linker2": branches(map[string]any{"a": found("https://example.test/pr/2", "#2", "open")}),
	})
	r := h.run(context.Background(), h.plan(c))
	if got := h.read(c).Links[prKey]; got != "https://example.test/pr/1" {
		t.Errorf("link = %q", got)
	}
	if len(r.warnings) != 1 || !strings.Contains(r.warnings[0].Summary, "refresh-suite@suite/linker,") {
		t.Errorf("warnings = %+v", r.warnings)
	}
	if r.report.Failed {
		t.Error("a conflict is not a failure")
	}
}

func TestRunErrorFromOneLinkerDoesNotDiscardTheOther(t *testing.T) {
	h := newHarness(t)
	c := h.work("a")
	h.answer(map[string]any{
		"linker":  branches(map[string]any{"a": map[string]any{"error": "HTTP 401"}}),
		"linker2": branches(map[string]any{"a": found(link, "#1", "open")}),
	})
	r := h.run(context.Background(), h.plan(c))
	if h.read(c).Links[prKey] != link || !r.report.Failed || r.results[0].Failed {
		t.Errorf("result = %+v, report = %+v", r.results, r.report)
	}
	if len(r.warnings) != 1 || r.warnings[0].Token != diag.WarnExtensionFailed || strings.Contains(r.warnings[0].Summary, "401") {
		t.Errorf("warnings = %+v", r.warnings)
	}
}

func described(s *work.State) {
	s.SetLink(prKey, link, false)
	s.RecordCheck(prKey, "#1", &work.LinkStatus{Text: "open", Tone: work.ToneSuccess}, now.Add(-time.Hour))
}

func TestRunTransitionsOfASavedLink(t *testing.T) {
	cases := []struct {
		name   string
		script map[string]any
		failed bool
		value  string
		status string
		age    time.Duration
	}{
		{name: "status changes", script: branches(map[string]any{"a": map[string]any{"label": "#1", "status": map[string]any{"text": "merged", "tone": "info", "final": true}}}), value: link, status: "merged"},
		{name: "replaced", script: branches(map[string]any{"a": found("https://example.test/pr/9", "#9", "draft")}), value: "https://example.test/pr/9", status: "draft"},
		{name: "omitted clears the description", script: branches(map[string]any{}), value: link},
		{name: "item error keeps everything", script: branches(map[string]any{"a": map[string]any{"error": "boom"}}), value: link, status: "open", failed: true, age: time.Hour},
		{name: "invalid item keeps everything", script: branches(map[string]any{"a": map[string]any{"label": ""}}), value: link, status: "open", failed: true, age: time.Hour},
		{name: "failed run keeps everything", script: map[string]any{"mode": "exit1"}, value: link, status: "open", failed: true, age: time.Hour},
		{name: "invalid response keeps everything", script: map[string]any{"mode": "garbage"}, value: link, status: "open", failed: true, age: time.Hour},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "linker")
			c := h.work("a", described)
			h.answer(map[string]any{"linker": tc.script})
			r := h.run(context.Background(), h.plan(c))
			s := h.read(c)
			d := s.LinkDetails[prKey]
			status := ""
			if d.Status != nil {
				status = d.Status.Text
			}
			if s.Links[prKey] != tc.value || status != tc.status {
				t.Errorf("link = %q status = %q", s.Links[prKey], status)
			}
			if checked, _ := d.CheckedTime(); !checked.Equal(now.Add(-tc.age)) {
				t.Errorf("checked_at = %s", d.CheckedAt)
			}
			if r.report.Failed != tc.failed || len(r.results) != 1 || r.results[0].Failed != tc.failed {
				t.Errorf("report = %+v results = %+v", r.report, r.results)
			}
		})
	}
}

func TestRunFailedRunWarnsOnceAcrossWorks(t *testing.T) {
	h := newHarness(t, "linker")
	works := h.works(3)
	h.answer(map[string]any{"linker": map[string]any{"mode": "exit1"}})
	r := h.run(context.Background(), h.plan(works...))
	if len(r.warnings) != 1 || r.warnings[0].Work != "" {
		t.Fatalf("warnings = %+v", r.warnings)
	}
	if got := diag.FormatWarning(r.warnings[0]); !strings.HasPrefix(got, "warning: extension-failed: refresh-suite@suite/linker (refresh): ") {
		t.Errorf("line = %q", got)
	}
}

// changeWhileRunning holds the Linker's answer back, applies change and then
// lets the answer through.
func (h *harness) changeWhileRunning(c workcontext.Context, answer map[string]any, change func()) run {
	dir := h.t.TempDir()
	ready, release := filepath.Join(dir, "ready"), filepath.Join(dir, "release")
	answer["ready"], answer["wait_for"] = ready, release
	h.answer(map[string]any{"linker": answer})
	done := make(chan run)
	go func() { done <- h.run(context.Background(), h.plan(c)) }()
	waitFile(h.t, ready)
	change()
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		h.t.Fatal(err)
	}
	select {
	case r := <-done:
		return r
	case <-time.After(30 * time.Second):
		h.t.Fatal("refresh did not finish")
		return run{}
	}
}

func TestRunKeepsALinkSetWhileChecking(t *testing.T) {
	h := newHarness(t, "linker")
	c := h.work("a")
	r := h.changeWhileRunning(c, branches(map[string]any{"a": found(link, "#1", "open")}), func() {
		s := h.read(c)
		s.SetLink(prKey, "https://example.test/pr/mine", true)
		if err := work.Write(c.SnapshotPath, s); err != nil {
			t.Fatal(err)
		}
	})
	s := h.read(c)
	if s.Links[prKey] != "https://example.test/pr/mine" || s.LinkDetails[prKey].Label != "" {
		t.Errorf("links = %v, details = %+v", s.Links, s.LinkDetails)
	}
	if r.err != nil || r.results[0].After.Value != "https://example.test/pr/mine" {
		t.Errorf("results = %+v, %v", r.results, r.err)
	}
}

func TestRunDiscardsResultsForAnArchivedWork(t *testing.T) {
	h := newHarness(t, "linker")
	c := h.work("a")
	archived := filepath.Join(h.ws, "archived", "a")
	r := h.changeWhileRunning(c, branches(map[string]any{"a": found(link, "#1", "open")}), func() {
		s := h.read(c)
		s.Archive(now)
		if err := work.Write(c.SnapshotPath, s); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(archived), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(c.WorkDir, archived); err != nil {
			t.Fatal(err)
		}
	})
	if r.err != nil || len(r.results) != 1 || !r.results[0].Archived || r.report.Failed {
		t.Fatalf("run = %+v", r)
	}
	s, err := work.Read(filepath.Join(archived, "work-state.json"))
	if err != nil || len(s.Links) != 0 {
		t.Errorf("archived snapshot = %+v, %v", s, err)
	}
	if _, err := os.Stat(c.WorkDir); !os.IsNotExist(err) {
		t.Error("the active directory was recreated")
	}
}

// A manual link takes the administrative lock and then the Work lock, while a
// refresh holds the first and takes the second to commit. Both must finish.
func TestRunAndConcurrentManualLinkDoNotDeadlock(t *testing.T) {
	h := newHarness(t, "linker")
	c, other := h.work("a"), h.work("b")
	var component registry.Component
	for _, comp := range h.reg.Components {
		if comp.Name == "linker" {
			component = comp
		}
	}
	linkedManually := make(chan error, 1)
	r := h.changeWhileRunning(c, branches(map[string]any{"a": found(link, "#1", "open")}), func() {
		go func() {
			linkedManually <- adminstate.WithInvocation(context.Background(), h.home, component, func() error {
				_, err := extension.PublishLink(context.Background(), extension.PublishParams{
					Home: h.home, Expected: other, Component: component, Operation: extension.OpLink, Value: link,
					Reload: func() (*registry.Registry, error) {
						return adminstate.Revalidate(context.Background(), h.home, component)
					},
				})
				return err
			})
		}()
		time.Sleep(100 * time.Millisecond)
	})
	if r.err != nil || r.report.Failed {
		t.Fatalf("run = %+v", r)
	}
	select {
	case err := <-linkedManually:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("manual link never finished")
	}
}

func TestRunCancellationKeepsFinishedChecks(t *testing.T) {
	h := newHarness(t)
	fast, slow := h.work("a"), h.work("b")
	ready := filepath.Join(t.TempDir(), "ready")
	h.answer(map[string]any{
		"linker":  branches(map[string]any{"a": found(link, "#1", "open")}),
		"linker2": map[string]any{"mode": "hang", "ready": ready},
	})
	// One check per Linker, so one finishes while the other never does.
	only := func(name string, c workcontext.Context) Plan {
		reg := *h.reg
		reg.Components = nil
		for _, comp := range h.reg.Components {
			if comp.Name == name {
				reg.Components = append(reg.Components, comp)
			}
		}
		return NewPlan(Params{Registry: &reg, Works: []workcontext.Context{c}})
	}
	plan, hanging := only("linker", fast), only("linker2", slow)
	plan.Checks = append(plan.Checks, hanging.Checks...)
	hanging.batches[0].items[0].check = 1
	plan.batches = append(plan.batches, hanging.batches...)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var results []Result
	_, err := Run(ctx, plan, Options{Home: h.home, LockWait: time.Second, Done: func(r Result) {
		results = append(results, r)
		waitFile(t, ready)
		cancel()
	}})
	if diag.ExitCode(err) != diag.Cancelled.Code {
		t.Fatalf("err = %v", err)
	}
	if len(results) != 1 || h.read(fast).Links[prKey] != link || len(h.read(slow).LinkDetails) != 0 {
		t.Errorf("results = %+v", results)
	}
}
