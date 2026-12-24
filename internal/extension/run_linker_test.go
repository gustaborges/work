package extension

import (
	"context"
	"errors"
	"github.com/gustaborges/work/internal/plugin"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/registry"
)

func TestLinkerValueIsStoredWithProvenance(t *testing.T) {
	h := newHarness(t, "linker-value")
	rep := Run(context.Background(), h.ctx)

	if len(rep.Warnings) != 0 {
		t.Fatalf("warnings = %+v", rep.Warnings)
	}
	if got := h.snapshot().Links["scm.pull_request"]; got != "https://example.test/pr/212-from-linker" {
		t.Errorf("link = %q", got)
	}
	if len(h.idx.entries) != 1 {
		t.Fatalf("provenance = %+v", h.idx.entries)
	}
	p := h.idx.entries[0]
	if p.Section != "links" || p.Key != "scm.pull_request" || p.SourceComponent != "context-suite@suite/linker" ||
		p.SourceOperation != "discover" || p.WorkID != h.ctx.State.Work.ID || p.RecordedAt == "" {
		t.Errorf("provenance = %+v", p)
	}
	// linker2 stays silent by default, so it only produces a Running.
	if got := kindsFor(h, OpDiscover); !slices.Equal(got, []EventKind{Running, Linked, Running}) {
		t.Errorf("discover events = %v", got)
	}
	linked := h.rec.events[1]
	if linked.Key != "scm.pull_request" || linked.Operation != OpDiscover {
		t.Errorf("linked event = %+v", linked)
	}
}

func TestLinkerReceivesOnlyDeclaredInputs(t *testing.T) {
	h := newHarness(t, "linker-value")
	Run(context.Background(), h.ctx)

	ls := h.launches()
	if len(ls) == 0 || ls[0].Role != "linker" {
		t.Fatalf("launches = %+v", ls)
	}
	items, _ := ls[0].Stdin["items"].([]any)
	if len(ls[0].Stdin) != 1 || len(items) != 1 {
		t.Fatalf("stdin = %v, want one item", ls[0].Stdin)
	}
	item, _ := items[0].(map[string]any)
	inputs, _ := item["inputs"].(map[string]any)
	if len(item) != 2 || len(inputs) != 1 || inputs["worktree_path"] != h.ctx.WorktreePath {
		t.Errorf("item = %v, want only id and inputs.worktree_path", item)
	}
}

func TestLinkerWithoutValueIsSilent(t *testing.T) {
	h := newHarness(t, "linker-none,linker2-none")
	rep := Run(context.Background(), h.ctx)

	if len(rep.Warnings) != 0 || len(h.idx.entries) != 0 {
		t.Errorf("warnings=%+v provenance=%+v", rep.Warnings, h.idx.entries)
	}
	if len(h.snapshot().Links) != 0 {
		t.Errorf("links = %v", h.snapshot().Links)
	}
	for _, e := range h.rec.events {
		if e.Kind == Linked || e.Kind == Warned {
			t.Errorf("unexpected event %+v", e)
		}
	}
}

func TestLinkerEmptyValueIsAnInvalidResponse(t *testing.T) {
	h := newHarness(t, "linker-empty-value")
	rep := Run(context.Background(), h.ctx)

	if len(rep.Warnings) != 1 || rep.Warnings[0].Token != diag.WarnExtensionResponseInvalid {
		t.Fatalf("warnings = %+v", rep.Warnings)
	}
	if len(h.snapshot().Links) != 0 || len(h.idx.entries) != 0 {
		t.Errorf("something was persisted: %v %v", h.snapshot().Links, h.idx.entries)
	}
}

func TestSameKeyLinkersLastInOrderWins(t *testing.T) {
	h := newHarness(t, "linker-value,linker2-value")
	Run(context.Background(), h.ctx)

	if got := h.snapshot().Links["scm.pull_request"]; got != "https://example.test/pr/212-from-linker2" {
		t.Errorf("link = %q, want linker2's value", got)
	}
	if n := len(h.idx.entries); n != 2 || h.idx.entries[1].SourceComponent != "context-suite@suite/linker2" {
		t.Errorf("provenance = %+v", h.idx.entries)
	}
}

func TestKnownStarterLinkSkipsDiscovery(t *testing.T) {
	h := newHarness(t, "linker-value")
	h.ctx.State.Links["scm.pull_request"] = "https://example.test/from-starter"
	st := h.snapshot()
	st.Links["scm.pull_request"] = "https://example.test/from-starter"
	if err := workWrite(h, st); err != nil {
		t.Fatal(err)
	}
	rep := Run(context.Background(), h.ctx)

	if got := h.snapshot().Links["scm.pull_request"]; got != "https://example.test/from-starter" {
		t.Errorf("link = %q", got)
	}
	for _, launch := range h.launches() {
		if launch.Role == "linker" || launch.Role == "linker2" {
			t.Fatal(launch)
		}
	}
	if len(kindsFor(h, OpDiscover)) != 0 || len(rep.Warnings) != 0 || len(h.idx.entries) != 0 {
		t.Fatal("known discovery left traces")
	}
}

func TestPersistFailureIsAWarningAndKeepsEarlierResults(t *testing.T) {
	h := newHarness(t, "linker-value,linker2-value")
	h.ctx.SnapshotPath = filepath.Join(h.ctx.WorkDir, "missing", "work-state.json")
	rep := Run(context.Background(), h.ctx)

	if len(rep.Warnings) != 2 {
		t.Fatalf("warnings = %+v", rep.Warnings)
	}
	for _, w := range rep.Warnings {
		if w.Token != diag.WarnExtensionPersistFailed || w.Operation != OpDiscover || w.Work == "" {
			t.Errorf("warning = %+v", w)
		}
	}
	for _, e := range h.rec.events {
		if e.Kind == Linked {
			t.Errorf("a link was reported although nothing persisted: %+v", e)
		}
	}
}

func TestProvenanceFailureDoesNotFailTheLinker(t *testing.T) {
	h := newHarness(t, "linker-value")
	h.idx.err = errors.New("disk full")
	rep := Run(context.Background(), h.ctx)

	if len(rep.Warnings) != 0 {
		t.Fatalf("warnings = %+v", rep.Warnings)
	}
	if h.snapshot().Links["scm.pull_request"] == "" {
		t.Error("link was not persisted")
	}
	if len(rep.Diagnostics) != 1 {
		t.Errorf("diagnostics = %v, want one debug note", rep.Diagnostics)
	}
	var sawLinked bool
	for _, e := range h.rec.events {
		sawLinked = sawLinked || e.Kind == Linked
	}
	if !sawLinked {
		t.Error("no Linked event")
	}
}

func TestRunOrderAndResultAreIdenticalAcrossRepeats(t *testing.T) {
	h := newHarness(t, "linker-value,linker2-value")
	fresh := h.snapshot()

	for i := range 20 {
		if err := workWrite(h, fresh); err != nil {
			t.Fatal(err)
		}
		h.rec.events, h.idx.entries = nil, nil
		Run(context.Background(), h.ctx)

		var order []string
		for _, e := range h.rec.events {
			if e.Kind == Running && e.Operation == OpDiscover {
				order = append(order, e.Component)
			}
		}
		if !slices.Equal(order, []string{"context-suite@suite/linker", "context-suite@suite/linker2"}) {
			t.Fatalf("run %d: order = %v", i, order)
		}
		if got := h.snapshot().Links["scm.pull_request"]; got != "https://example.test/pr/212-from-linker2" {
			t.Fatalf("run %d: link = %q", i, got)
		}
		if n := len(h.idx.entries); n != 2 || h.idx.entries[1].SourceComponent != "context-suite@suite/linker2" {
			t.Fatalf("run %d: provenance = %+v", i, h.idx.entries)
		}
	}
}

func TestAutomaticPublicationKeepsLatestStateAndRefusesArchive(t *testing.T) {
	for _, archived := range []bool{false, true} {
		h := newHarness(t, "linker-value")
		latest := h.snapshot()
		latest.Links["other.link"] = "newer"
		latest.Work.LastAccessedAt = "2026-03-01T00:00:00Z"
		if archived {
			latest.Archive(time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC))
		}
		if err := workWrite(h, latest); err != nil {
			t.Fatal(err)
		}
		r := newRunner(h.ctx)
		d := Eligible(h.ctx.Registry, plugin.RoleLinker, StartFinalized, r.subject())[0]
		if !r.runLinker(context.Background(), d) {
			t.Fatal("ordinary failure interrupted automatic start")
		}
		saved := h.snapshot()
		if saved.Work != latest.Work || saved.Links["other.link"] != "newer" {
			t.Fatal(saved)
		}
		if archived {
			if saved.Links["scm.pull_request"] != "" || len(r.report.Warnings) != 1 || r.report.Warnings[0].Token != diag.WarnExtensionPersistFailed {
				t.Fatal(saved, r.report)
			}
		} else if saved.Links["scm.pull_request"] == "" || len(r.report.Warnings) != 0 {
			t.Fatal(saved, r.report)
		}
	}
}

func TestLinkerPhaseDoesNotChainNewInputs(t *testing.T) {
	h := newHarness(t, "linker-value,linker2-value")
	for i := range h.ctx.Registry.Components {
		c := &h.ctx.Registry.Components[i]
		if c.Name == "linker2" {
			c.Inputs = []string{"link:scm.pull_request"}
			c.Key = "github.issue"
		}
	}
	Run(context.Background(), h.ctx)
	for _, launch := range h.launches() {
		if launch.Role == "linker2" {
			t.Fatal("new link activated a Linker during the phase")
		}
	}
	if h.snapshot().Links["scm.pull_request"] == "" {
		t.Fatal("missing eligible first Linker")
	}
}

func TestStartDiscoverySavesTheDescription(t *testing.T) {
	h := newHarness(t, "linker-described")
	now := time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)
	h.ctx.Now = func() time.Time { return now }
	if rep := Run(context.Background(), h.ctx); len(rep.Warnings) != 0 {
		t.Fatalf("warnings = %+v", rep.Warnings)
	}
	got := h.snapshot().LinkDetails["scm.pull_request"]
	if got.Label != "#212" || got.Status == nil || got.Status.Text != "open" || got.CheckedAt != "2026-12-23T20:00:00Z" || got.Pinned {
		t.Errorf("details = %+v", got)
	}
}

func TestStartDiscoveryRecordsAnEmptyCheck(t *testing.T) {
	h := newHarness(t, "linker-none,linker2-none")
	Run(context.Background(), h.ctx)
	st := h.snapshot()
	d := st.LinkDetails["scm.pull_request"]
	if len(st.Links) != 0 || d.CheckedAt == "" || d.Label != "" || d.Status != nil {
		t.Errorf("links = %v, details = %+v", st.Links, st.LinkDetails)
	}
}

func TestStartDiscoveryItemErrorIsAWarningAndRecordsNothing(t *testing.T) {
	h := newHarness(t, "linker-item-error,linker2-none")
	// linker2 alone would record its empty check, so leave only the failing one.
	h.ctx.Registry.Components = slices.DeleteFunc(h.ctx.Registry.Components, func(c registry.Component) bool { return c.Name == "linker2" })
	rep := Run(context.Background(), h.ctx)
	if len(rep.Warnings) != 1 || rep.Warnings[0].Token != diag.WarnExtensionFailed || strings.Contains(rep.Warnings[0].Summary, "401") {
		t.Fatalf("warnings = %+v", rep.Warnings)
	}
	if st := h.snapshot(); len(st.Links) != 0 || len(st.LinkDetails) != 0 {
		t.Errorf("something was saved: %v %v", st.Links, st.LinkDetails)
	}
}

func TestStartDiscoveryItemErrorSuggestsRefreshOnlyWhenItWouldAskAgain(t *testing.T) {
	for _, subscribes := range []bool{false, true} {
		h := newHarness(t, "linker-item-error,linker2-none")
		h.ctx.Registry.Components = slices.DeleteFunc(h.ctx.Registry.Components, func(c registry.Component) bool { return c.Name == "linker2" })
		for i, c := range h.ctx.Registry.Components {
			if c.Name != "linker" {
				continue
			}
			d := *c.Discover
			d.On = slices.DeleteFunc(slices.Clone(d.On), func(s plugin.Subscription) bool { return s.Event == plugin.EventRefreshRequested })
			if subscribes {
				d.On = append(d.On, plugin.Subscription{Event: plugin.EventRefreshRequested})
			}
			h.ctx.Registry.Components[i].Discover = &d
		}
		rep := Run(context.Background(), h.ctx)
		if len(rep.Warnings) != 1 {
			t.Fatalf("warnings = %+v", rep.Warnings)
		}
		if got := strings.Contains(rep.Warnings[0].Hint, "work refresh"); got != subscribes {
			t.Errorf("subscribes = %v, hint = %q", subscribes, rep.Warnings[0].Hint)
		}
	}
}
