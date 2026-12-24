package present

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func workOptions() []Option[string] {
	column := func(status string) *Column { return &Column{Label: "#1", Status: status} }
	return []Option[string]{
		{ID: "a", Value: "a", Primary: "repo  alpha", Secondary: "now • alpha", Column: column("open")},
		{ID: "b", Value: "b", Primary: "repo  bravo", Secondary: "now • bravo", Column: column("open")},
		{ID: "c", Value: "c", Primary: "repo  charlie", Secondary: "now • charlie", Column: &Column{}},
	}
}

// focusedLine is the first line of the focused row.
func focusedLine(screen string) string {
	for line := range strings.SplitSeq(ansi.Strip(screen), "\n") {
		if strings.HasPrefix(line, "❯ ") {
			return line
		}
	}
	return ""
}

func TestSelectRowUpdatesKeepTheCursorAndRefilter(t *testing.T) {
	options := workOptions()
	m := newSelectModel(IO{}, SelectSpec[string]{Title: "Resume", Filterable: true, Options: options})
	var step stepModel = m
	step, _ = feed(step, press("down"), press("/"))
	step = typeText(step, "open")
	step, _ = feed(step, press("down"))
	if got := focusedLine(stepBody(step)); !strings.Contains(got, "bravo") {
		t.Fatalf("focused = %q", got)
	}

	// Charlie starts matching and the focused Work stops matching.
	step, _ = feed(step, RowUpdate{ID: "c", Column: Column{Label: "#3", Status: "open"}})
	step, _ = feed(step, RowUpdate{ID: "b", Column: Column{Label: "#1", Status: "merged"}})
	body := stepBody(step)
	if got := focusedLine(body); !strings.Contains(got, "bravo") || !strings.Contains(got, "merged") {
		t.Fatalf("focused = %q\n%s", got, body)
	}
	if !strings.Contains(body, "charlie") {
		t.Fatalf("the newly matching Work is missing:\n%s", body)
	}
	if options[1].Column.Status != "open" {
		t.Error("the caller's options were changed")
	}

	// A new query drops the held row.
	step, _ = feed(step, press("backspace"))
	step = typeText(step, "n")
	if body := stepBody(step); strings.Contains(body, "bravo") {
		t.Fatalf("bravo no longer matches:\n%s", body)
	}
	// Updates for unknown rows are ignored.
	feed(step, RowUpdate{ID: "zz"})
}

func TestSelectListensForUpdates(t *testing.T) {
	updates := make(chan RowUpdate, 1)
	m := newSelectModel(IO{}, SelectSpec[string]{Options: workOptions(), Updates: updates})
	updates <- RowUpdate{ID: "a", Column: Column{Status: "draft"}}
	msg := m.Init()()
	next, cmd := m.Update(msg)
	if !strings.Contains(stepBody(next), "draft") || cmd == nil {
		t.Fatalf("update not applied: %#v", msg)
	}
	close(updates)
	if msg := cmd(); msg != nil {
		t.Fatalf("closed channel delivered %#v", msg)
	}
	if newSelectModel(IO{}, SelectSpec[string]{Options: workOptions()}).Init() != nil {
		t.Error("a list without updates has nothing to wait for")
	}
}

func TestPickerWorkRowsAndUpdates(t *testing.T) {
	spec := pickerListSpec(3)
	for i := range spec.Items {
		spec.Items[i].Preview = ""
		spec.Items[i].Meta = "now • branch"
		spec.Items[i].Column = &Column{Label: "#1", Status: "open"}
	}
	spec.Items[0].Status = "! Uncommitted changes"
	m := pickerFixture(t, spec)
	m.Update(tea.WindowSizeMsg{Width: 88, Height: 30})

	lines := strings.Split(ansi.Strip(screenOf(m)), "\n")
	var first int
	for i, l := range lines {
		if strings.HasPrefix(l, "❯ ") {
			first = i
			break
		}
	}
	if !strings.Contains(lines[first], "Thing 00") || !strings.Contains(lines[first], "#1   open") ||
		!strings.Contains(lines[first+1], "now • branch") || !strings.Contains(lines[first+1], "! Uncommitted changes") ||
		strings.TrimSpace(lines[first+2]) != "" || !strings.Contains(lines[first+3], "Thing 01") {
		t.Fatalf("rows:\n%s", strings.Join(lines, "\n"))
	}

	keys(m, "down", "/")
	for _, r := range "open" {
		keys(m, string(r))
	}
	keys(m, "down")
	m.Update(RowUpdate{ID: "id01", Column: Column{Label: "#1", Status: "merged"}})
	if got := focusedLine(screenOf(m)); !strings.Contains(got, "Thing 01") || !strings.Contains(got, "merged") {
		t.Fatalf("focused = %q\n%s", got, screenOf(m))
	}
	keys(m, "ctrl+u")
	for _, r := range "merged" {
		keys(m, string(r))
	}
	requireContains(t, screenOf(m), "Thing 01", "1 match")
	if strings.Contains(screenOf(m), "Thing 00") {
		t.Fatalf("filter ignores the column:\n%s", screenOf(m))
	}
}

// A Work is never split across the viewport, whatever its height.
func TestWorkRowsAreNeverSplit(t *testing.T) {
	spec := pickerListSpec(9)
	for i := range spec.Items {
		spec.Items[i].Preview, spec.Items[i].Meta, spec.Items[i].Status = "", "now • branch", "! warn"
		spec.Items[i].Column = &Column{Status: "open"}
	}
	m := pickerFixture(t, spec)
	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 14}, {Width: 60, Height: 17}, {Width: 40, Height: 24}} {
		m.Update(size)
		for range spec.Items {
			screen := ansi.Strip(screenOf(m))
			if names, warnings := strings.Count(screen, "Thing "), strings.Count(screen, "! warn"); names != warnings || names == 0 {
				t.Fatalf("%v: %d names, %d warnings:\n%s", size, names, warnings, screen)
			}
			keys(m, "down")
		}
		keys(m, "home")
	}
}
