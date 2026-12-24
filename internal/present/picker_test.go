package present

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gustaborges/work/internal/diag"
)

func pickerFixture(t *testing.T, spec PickerSpec) *pickerModel {
	t.Helper()
	m, err := newPickerModel(IO{}, spec)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func pickerListSpec(n int) PickerSpec {
	spec := PickerSpec{Title: "Pick things", Scope: "Scope · here", Noun: "things", NounOne: "thing", ExitLabel: "exit", SelectLabel: "Select thing", RemoveLabel: "Remove from selection"}
	for i := range n {
		id := fmt.Sprintf("id%02d", i)
		spec.Items = append(spec.Items, PickerItem{ID: id, Title: fmt.Sprintf("Thing %02d", i), Preview: "preview of " + id, Details: PickerPage{Title: "About " + id}})
	}
	spec.Review = func(ids []string) (PickerReview, error) {
		return PickerReview{PickerPrompt: PickerPrompt{Page: PickerPage{Title: fmt.Sprintf("Run %d?", len(ids)), Blocks: []PickerBlock{{Text: strings.Join(ids, "\n")}}}, Accept: "Run", Reject: "Cancel"}}, nil
	}
	return spec
}

func keys(m *pickerModel, presses ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range presses {
		_, cmd = m.Update(press(k))
		m.View()
	}
	return cmd
}

func screenOf(m *pickerModel) string { return m.View().Content }

func requireContains(t *testing.T, screen string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(screen, w) {
			t.Fatalf("screen lacks %q:\n%s", w, screen)
		}
	}
}

func TestPickerSelectsReviewsAndAccepts(t *testing.T) {
	m := pickerFixture(t, pickerListSpec(3))
	requireContains(t, screenOf(m), "Pick things", "Scope · here", "Filter…", "❯ [ ] Thing 00", "preview of id00", "3 things · 0 selected", "Enter review", "i details", "Esc exit")
	if cmd := keys(m, "enter"); cmd != nil || m.pos().screen != pickerList {
		t.Fatal("Enter with nothing selected must stay on the list")
	}
	keys(m, "down", "down", "space", "up", "up", "space")
	requireContains(t, screenOf(m), "[x] Thing 00", "[x] Thing 02", "2 selected", "Enter review 2")
	keys(m, "enter")
	requireContains(t, screenOf(m), "Run 2?", "id00", "id02", "❯ Cancel", "  Run", "Esc back")
	keys(m, "enter")
	if m.pos().screen != pickerList || m.done {
		t.Fatal("the review must start on the rejecting choice and return to the list")
	}
	cmd := keys(m, "enter", "down", "enter")
	if cmd == nil {
		t.Fatal("accepting must quit")
	}
	got, err := m.result()
	if err != nil || !slices.Equal(got.Selected, []string{"id00", "id02"}) {
		t.Fatalf("result = %+v, %v", got, err)
	}
}

func TestPickerFilterKeepsSelectionAndDetailsKeepPosition(t *testing.T) {
	m := pickerFixture(t, pickerListSpec(30))
	keys(m, "space", "/", "1", "9")
	requireContains(t, screenOf(m), "Filter: 19█", "Thing 19", "1 match · 1 selected")
	keys(m, "enter")
	if m.filtering || m.query != "19" {
		t.Fatal("Enter must leave the filter and keep the query")
	}
	keys(m, "i")
	requireContains(t, screenOf(m), "About id19", "❯ Select thing", "Esc back")
	keys(m, "enter")
	requireContains(t, screenOf(m), "[x] Thing 19", "Filter: 19", "2 selected")
	keys(m, "/", "z", "z", "esc")
	requireContains(t, screenOf(m), "No matches.", "0 matches · 2 selected")
	keys(m, "/", "backspace", "backspace", "backspace", "backspace", "esc")
	for range 25 {
		keys(m, "down")
	}
	cursor, offset := m.cursor, m.offset
	if offset == 0 {
		t.Fatal("a long list must scroll")
	}
	requireContains(t, screenOf(m), fmt.Sprintf("%d–26 of 30 · 2 selected", offset+1))
	keys(m, "i", "esc")
	if m.cursor != cursor || m.offset != offset {
		t.Fatalf("details lost the position: %d/%d, want %d/%d", m.cursor, m.offset, cursor, offset)
	}
}

func TestPickerUnavailableOpensDetailsInsteadOfToggling(t *testing.T) {
	spec := pickerListSpec(1)
	spec.Items = append(spec.Items, PickerItem{ID: "blocked", Title: "Blocked", Status: "Unavailable", Unavailable: true,
		Details: PickerPage{Title: "Blocked", Blocks: []PickerBlock{{Text: "Requirements", Checks: []PickerCheck{{Label: "Plugin enabled", Met: true}, {Label: "Link", Value: "github.issue"}}}}}})
	m := pickerFixture(t, spec)
	keys(m, "down", "space")
	screen := screenOf(m)
	requireContains(t, screen, "Requirements", "✔ Plugin enabled", "✘ Link", "github.issue   missing")
	if strings.Contains(screen, "Select thing") {
		t.Fatalf("an unavailable item offered selection:\n%s", screen)
	}
	keys(m, "enter", "esc")
	if len(m.selection()) != 0 {
		t.Fatal("an unavailable item was selected")
	}
	requireContains(t, screenOf(m), "Unavailable", "0 selected")
}

func TestPickerFollowUps(t *testing.T) {
	spec := pickerListSpec(3)
	review := spec.Review
	spec.Review = func(ids []string) (PickerReview, error) {
		r, err := review(ids)
		for _, id := range ids {
			r.FollowUps = append(r.FollowUps, PickerFollowUp{ID: id, PickerPrompt: PickerPrompt{Page: PickerPage{Title: "Sure about " + id + "?"}, Accept: "Anyway", Reject: "Keep", Danger: true}})
		}
		return r, err
	}
	m := pickerFixture(t, spec)
	keys(m, "space", "down", "space", "enter", "down", "enter")
	requireContains(t, screenOf(m), "Sure about id00?", "❯ Keep", "Anyway", "Esc back")
	keys(m, "down", "enter")
	requireContains(t, screenOf(m), "Sure about id01?", "❯ Keep")
	keys(m, "esc")
	if m.pos().screen != pickerConfirm {
		t.Fatal("Esc from any follow-up returns to the review")
	}
	cmd := keys(m, "down", "enter", "enter", "down", "enter")
	got, err := m.result()
	if cmd == nil || err != nil || !slices.Equal(got.Declined, []string{"id00"}) {
		t.Fatalf("result = %+v, %v", got, err)
	}
}

func TestPickerDirectReviewCancels(t *testing.T) {
	for _, presses := range [][]string{{"enter"}, {"esc"}, {"ctrl+c"}} {
		spec := pickerListSpec(2)
		spec.Direct = []string{"id01"}
		m := pickerFixture(t, spec)
		requireContains(t, screenOf(m), "Run 1?", "Esc cancel")
		if cmd := keys(m, presses...); cmd == nil {
			t.Fatalf("%v must quit", presses)
		}
		if _, err := m.result(); diag.ExitCode(err) != diag.Cancelled.Code {
			t.Fatalf("%v: %v, want cancelled", presses, err)
		}
	}
}

func TestPickerReviewErrorEndsThePicker(t *testing.T) {
	spec := pickerListSpec(1)
	boom := errors.New("boom")
	spec.Review = func([]string) (PickerReview, error) { return PickerReview{}, boom }
	m := pickerFixture(t, spec)
	if cmd := keys(m, "space", "enter"); cmd == nil {
		t.Fatal("a review error must quit")
	}
	if _, err := m.result(); !errors.Is(err, boom) {
		t.Fatal(err)
	}
}

func TestPickerFitsEveryViewport(t *testing.T) {
	spec := pickerListSpec(20)
	for i := range spec.Items {
		spec.Items[i].Meta = "feature/a-rather-long-branch-name-that-cannot-fit"
		spec.Items[i].Status = "! Uncommitted changes"
	}
	spec.Items[1].Detail = "/home/someone/work/in-progress/a-very-long-repository-name_and_branch/worktree"
	spec.Review = func([]string) (PickerReview, error) {
		long := strings.Repeat("consequence line\n", 60)
		return PickerReview{PickerPrompt: PickerPrompt{Page: PickerPage{Title: "Review", Blocks: []PickerBlock{{Text: long}}}, Accept: "Go", Reject: "Stay"}}, nil
	}
	for _, size := range [][2]int{{40, 10}, {60, 18}, {80, 24}, {120, 30}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			m := pickerFixture(t, spec)
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			check := func(wants ...string) {
				t.Helper()
				lines := strings.Split(screenOf(m), "\n")
				if len(lines) > size[1] {
					t.Fatalf("%d lines in %d rows:\n%s", len(lines), size[1], screenOf(m))
				}
				for _, l := range lines {
					if DisplayWidth(l) > size[0] {
						t.Fatalf("line wider than %d: %q", size[0], l)
					}
				}
				requireContains(t, screenOf(m), wants...)
			}
			check("❯ [ ] Thing 00", "of 20 · 0 selected", "! Uncommitted")
			keys(m, "down", "down", "down", "down", "space")
			check("❯ [x] Thing 04", "1 selected")
			keys(m, "enter")
			check("Review", "❯ Stay", "Go", "PgUp/PgDn", "Esc back")
			keys(m, "down")
			check("❯ Go")
		})
	}
}

func TestPickerColourOffEmitsNoEscapes(t *testing.T) {
	m := pickerFixture(t, pickerListSpec(3))
	keys(m, "space")
	if s := screenOf(m); strings.Contains(s, "\x1b") {
		t.Fatalf("escape bytes without colour: %q", s)
	}
}
