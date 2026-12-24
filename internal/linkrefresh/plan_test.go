package linkrefresh

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workcontext"
)

const link = "https://example.test/pr/1"

func linked(value string, pinned bool) func(*work.State) {
	return func(s *work.State) { s.SetLink(prKey, value, pinned) }
}

func TestPlanBatchesAtMostTwentyItemsPerRun(t *testing.T) {
	h := newHarness(t)
	for n, runs := range map[int]int{1: 1, 12: 1, 20: 1, 21: 2} {
		plan := h.plan(h.works(n)...)
		if len(plan.Checks) != n || len(plan.batches) != 2*runs {
			t.Errorf("%d Works: %d checks, %d batches, want %d per Linker", n, len(plan.Checks), len(plan.batches), runs)
		}
		if got := len(plan.components()); got != 2 {
			t.Errorf("components = %d", got)
		}
	}
}

func TestPlanEligibility(t *testing.T) {
	h := newHarness(t, "linker")
	cases := []struct {
		name       string
		edit       func(*work.State)
		asked      bool
		mayReplace bool
		inputs     []string
	}{
		{name: "no link discovers", asked: true, inputs: []string{"branch", "worktree_path"}},
		{name: "recognized link is described and may be replaced", edit: linked(link, false), asked: true, mayReplace: true, inputs: []string{"branch", "worktree_path"}},
		{name: "manual link is described only", edit: linked(link, true), asked: true, inputs: []string{"branch"}},
		{name: "unrecognized link", edit: linked("https://elsewhere.test/1", false)},
	}
	for i, tc := range cases {
		var edits []func(*work.State)
		if tc.edit != nil {
			edits = append(edits, tc.edit)
		}
		plan := h.plan(h.work(string(rune('a'+i)), edits...))
		if !tc.asked {
			if len(plan.Checks) != 0 {
				t.Errorf("%s: planned %+v", tc.name, plan.Checks)
			}
			continue
		}
		if len(plan.batches) != 1 {
			t.Errorf("%s: batches = %d", tc.name, len(plan.batches))
			continue
		}
		q := plan.batches[0].items[0].query
		var inputs []string
		for k := range q.Inputs {
			inputs = append(inputs, k)
		}
		slices.Sort(inputs)
		if q.MayReplace != tc.mayReplace || !slices.Equal(inputs, tc.inputs) {
			t.Errorf("%s: may_replace = %v, inputs = %v", tc.name, q.MayReplace, inputs)
		}
	}
}

func TestPlanSkipsDisabledPlugins(t *testing.T) {
	h := newHarness(t)
	for i := range h.reg.Packages {
		h.reg.Packages[i].Enabled = false
	}
	if plan := h.plan(h.work("a")); len(plan.Checks) != 0 {
		t.Errorf("planned %+v", plan.Checks)
	}
}

func TestPlanDue(t *testing.T) {
	h := newHarness(t, "linker")
	checked := func(age time.Duration, final bool) func(*work.State) {
		return func(s *work.State) {
			s.SetLink(prKey, link, false)
			s.RecordCheck(prKey, "#1", &work.LinkStatus{Text: "open", Tone: work.ToneInfo, Final: final}, now.Add(-age))
		}
	}
	due := &Due{Keys: []string{prKey}, Freshness: 10 * time.Minute}
	for i, tc := range []struct {
		name string
		edit func(*work.State)
		due  *Due
		want bool
	}{
		{"never checked", linked(link, false), due, true},
		{"stale", checked(11*time.Minute, false), due, true},
		{"fresh", checked(9*time.Minute, false), due, false},
		{"zero freshness", checked(0, false), &Due{Keys: []string{prKey}}, true},
		{"final", checked(time.Hour, true), due, false},
		{"key not listed", linked(link, false), &Due{Keys: []string{"github.issue"}}, false},
		{"no list keys", linked(link, false), &Due{}, false},
		{"forced ignores age and finality", checked(0, true), nil, true},
	} {
		c := h.work(string(rune('a'+i)), tc.edit)
		plan := NewPlan(Params{Registry: h.reg, Works: []workcontext.Context{c}, Due: tc.due, Now: func() time.Time { return now }})
		if got := len(plan.Checks) == 1; got != tc.want {
			t.Errorf("%s: planned = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A review keeps its pinned link and is never searched for new ones.
func TestPlanNeverDiscoversInAReview(t *testing.T) {
	h := newHarness(t, "linker")
	review := func(s *work.State) {
		s.Work.StartMode, s.Work.Slug, s.Work.BranchConvention = work.StartModeReview, "", ""
		s.Work.BaseCommit, s.Work.HeadCommit = strings.Repeat("a", 40), strings.Repeat("b", 40)
	}
	if plan := h.plan(h.work("unlinked", func(s *work.State) { review(s); s.SetLink(work.ReviewLinkKey, "https://elsewhere.test/1", true) })); len(plan.Checks) != 0 {
		t.Errorf("planned %+v", plan.Checks)
	}
	plan := h.plan(h.work("linked", func(s *work.State) { review(s); s.SetLink(prKey, link, true) }))
	if len(plan.batches) != 1 || plan.batches[0].items[0].query.MayReplace {
		t.Errorf("batches = %+v", plan.batches)
	}
}
