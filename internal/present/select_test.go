package present

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func testSelectModel(spec SelectSpec[string]) selectModel[string] {
	m := newSelectModel(IO{}, spec)
	m.th = offTheme()
	next, _ := m.Update(tea.WindowSizeMsg{Width: 60, Height: 24})
	return next.(selectModel[string])
}

func branchOptions() []Option[string] {
	return []Option[string]{
		{Value: "origin/main", Primary: "origin/main", Secondary: "5c56cbc", Group: "Remote"},
		{Value: "origin/dev", Primary: "origin/dev", Secondary: "a1b2c3d", Group: "Remote"},
		{Value: "main", Primary: "main", Secondary: "5c56cbc", Group: "Local"},
		{Value: "feature/x", Primary: "feature/x", Secondary: "deadbee", Group: "Local"},
	}
}

// bodyLines returns the option lines of one rendered frame.
func bodyLines(v string) []string {
	var out []string
	for _, ln := range strings.Split(v, "\n") {
		if strings.Contains(ln, "origin/") || strings.Contains(ln, "  main") || strings.Contains(ln, "feature/") {
			out = append(out, ln)
		}
	}
	return out
}

func TestSelectGeometryStableAcrossMoveFilterTab(t *testing.T) {
	m := testSelectModel(SelectSpec[string]{Title: "Base branch", Options: branchOptions(), Grouped: true, Filterable: true})

	frame0 := stepBody(m)
	cols0 := primaryColumnsOf(frame0)

	// Move focus down.
	next, _ := m.Update(press("down"))
	m = next.(selectModel[string])
	if got := primaryColumnsOf(stepBody(m)); !equalInts(got, cols0) {
		t.Errorf("primary columns shifted on move: %v -> %v", cols0, got)
	}

	// Switch tab.
	next, _ = m.Update(press("right"))
	m = next.(selectModel[string])
	if got := primaryColumnsOf(stepBody(m)); !allEqual(got, cols0[0]) {
		t.Errorf("primary columns shifted on tab switch: want all %d, got %v", cols0[0], got)
	}

	// Filter.
	next, _ = m.Update(press("/"))
	m = next.(selectModel[string])
	m = typeText(m, "feat").(selectModel[string])
	for _, c := range primaryColumnsOf(stepBody(m)) {
		if c != cols0[0] {
			t.Errorf("primary column shifted while filtering: %d != %d", c, cols0[0])
		}
	}
}

func TestSelectFocusedRowIsIdentifiableWithColourOff(t *testing.T) {
	// With colour off, focus must still be identifiable — the "❯ " marker.
	m := testSelectModel(SelectSpec[string]{Title: "Pick", Options: branchOptions()})
	v := stepBody(m)
	if !strings.Contains(v, "❯ origin/main") {
		t.Errorf("focused row lacks the ❯ marker:\n%s", v)
	}
	// Unfocused rows use the equal-width blank marker.
	if !strings.Contains(v, "  origin/dev") {
		t.Errorf("unfocused row lacks the blank marker slot:\n%s", v)
	}
}

func TestSelectFrameNeverExceedsHeight(t *testing.T) {
	opts := make([]Option[string], 30)
	for i := range opts {
		opts[i] = Option[string]{Value: string(rune('a' + i)), Primary: strings.Repeat("x", 80), Secondary: "meta"}
	}
	m := newSelectModel(IO{}, SelectSpec[string]{Title: "T", Options: opts, Filterable: true})
	m.th = offTheme()
	for _, size := range []tea.WindowSizeMsg{{Width: 40, Height: 10}, {Width: 80, Height: 24}, {Width: 160, Height: 50}} {
		next, _ := m.Update(size)
		mm := next.(selectModel[string])
		v := clampedFrame(mm, size.Width, size.Height)
		if n := strings.Count(v, "\n") + 1; n > size.Height {
			t.Errorf("%dx%d: frame is %d lines\n%s", size.Width, size.Height, n, v)
		}
		for _, line := range strings.Split(v, "\n") {
			if DisplayWidth(line) > size.Width {
				t.Errorf("%dx%d: line wider than viewport (%d): %q", size.Width, size.Height, DisplayWidth(line), line)
			}
		}
	}
}

func TestSelectFinalStatus(t *testing.T) {
	m := testSelectModel(SelectSpec[string]{
		Title:   "Base branch",
		Options: branchOptions(),
		Receipt: func(o Option[string]) string { return o.Primary + "  " + o.Secondary },
	})
	next, _ := m.Update(press("enter"))
	cm := next.(selectModel[string])
	if !cm.status().done || cm.state != listCompleted {
		t.Fatalf("enter did not complete: done=%v state=%d", cm.status().done, cm.state)
	}
	if got := cm.status().receipt; got != "Base branch\n  ✔ origin/main  5c56cbc\n\n" {
		t.Errorf("completed receipt = %q", got)
	}
	if cm.status().answer != "origin/main" {
		t.Errorf("answer = %v, want origin/main", cm.status().answer)
	}
	if stepBody(cm) != "" {
		t.Errorf("completed body should be empty so the list clears, got %q", stepBody(cm))
	}

	// A cancelled selector leaves no receipt; the border prints the notice.
	for _, key := range []string{"q", "esc", "ctrl+c"} {
		mm := testSelectModel(SelectSpec[string]{Title: "T", Options: branchOptions()})
		next, _ := mm.Update(press(key))
		cancelled := next.(selectModel[string])
		if !cancelled.status().cancelled || cancelled.state != listCancelled || cancelled.status().receipt != "" {
			t.Errorf("%s: cancel receipt = %q (state %d)", key, cancelled.status().receipt, cancelled.state)
		}
	}
}

func TestSelectReturnsChosenValue(t *testing.T) {
	m := testSelectModel(SelectSpec[string]{Title: "T", Options: branchOptions()})
	next, _ := m.Update(press("down"))
	next, _ = next.Update(press("enter"))
	got := next.(selectModel[string])
	if v := got.spec.Options[got.chosen].Value; v != "origin/dev" {
		t.Errorf("chosen value = %q, want origin/dev", v)
	}
}

func TestSelectGroupedHidesBarWithOneGroup(t *testing.T) {
	opts := []Option[string]{
		{Value: "a", Primary: "a", Group: "Local"},
		{Value: "b", Primary: "b", Group: "Local"},
	}
	m := testSelectModel(SelectSpec[string]{Title: "T", Options: opts, Grouped: true})
	if m.tabs != nil {
		t.Errorf("tab bar shown for a single group: %v", m.tabs)
	}
	if strings.Contains(stepBody(m), "[Local]") {
		t.Errorf("single-group tab rendered:\n%s", stepBody(m))
	}
}

func TestSelectEmptyGroupNeverRendered(t *testing.T) {
	opts := []Option[string]{
		{Value: "a", Primary: "a", Group: "Remote"},
		{Value: "b", Primary: "b", Group: "Local"},
		{Value: "c", Primary: "c", Group: ""}, // ungrouped: not a tab
	}
	m := testSelectModel(SelectSpec[string]{Title: "T", Options: opts, Grouped: true})
	if strings.Join(m.tabs, ",") != "Remote,Local" {
		t.Errorf("tabs = %v, want [Remote Local]", m.tabs)
	}
}

// primaryColumnsOf returns the primary-text start column for each option line in
// a select frame.
func primaryColumnsOf(v string) []int {
	var cols []int
	for _, line := range bodyLines(v) {
		trimmed := strings.TrimLeft(line, " ")
		if strings.HasPrefix(line, "❯ ") {
			trimmed = strings.TrimPrefix(line, "❯ ")
		}
		cols = append(cols, DisplayWidth(line)-DisplayWidth(trimmed))
	}
	return cols
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func allEqual(a []int, v int) bool {
	for _, x := range a {
		if x != v {
			return false
		}
	}
	return len(a) > 0
}

func TestSelectAlternateAction(t *testing.T) {
	var alternated bool
	spec := SelectSpec[string]{
		Title: "Resume a Review", Options: branchOptions(), Filterable: true,
		EnterLabel: "go", Alternate: &Action{Key: "r", Label: "review"}, alternated: &alternated,
	}
	m := testSelectModel(spec)
	if v := stepBody(m); !strings.Contains(v, "go") || !strings.Contains(v, "review") {
		t.Errorf("hints lack the actions:\n%s", v)
	}

	next, _ := m.Update(press("r"))
	got := next.(selectModel[string])
	if got.state != listCompleted || !alternated || got.status().answer != "origin/main" {
		t.Errorf("r: state %v, alternate %v, answer %v", got.state, alternated, got.status().answer)
	}

	alternated = false
	next, _ = m.Update(press("enter"))
	if got := next.(selectModel[string]); got.state != listCompleted || alternated {
		t.Errorf("enter: state %v, alternate %v", got.state, alternated)
	}

	// While filtering, the key is text.
	next, _ = m.Update(press("/"))
	next, _ = next.(selectModel[string]).Update(press("r"))
	if got := next.(selectModel[string]); got.state == listCompleted || got.filter != "r" || alternated {
		t.Errorf("filtering: state %v, filter %q, alternate %v", got.state, got.filter, alternated)
	}
}

func TestSelectSkipsDisabledOptions(t *testing.T) {
	spec := SelectSpec[string]{Title: "Reviewer", Options: []Option[string]{
		{Value: "a", Primary: "A", Disabled: "cannot get a.doc"},
		{Value: "b", Primary: "B"},
	}}
	m := newSelectModel(IO{}, spec)
	if m.cursor != 1 {
		t.Fatalf("the cursor starts on %d", m.cursor)
	}
	up, _ := m.handleKey(tea.KeyPressMsg{Code: tea.KeyUp})
	after, _ := up.(selectModel[string]).handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if after.status().done {
		t.Fatal("a disabled option was chosen")
	}
	if body := after.body(60, 20); !strings.Contains(body, "cannot get a.doc") {
		t.Errorf("the reason is not shown:\n%s", body)
	}
}
