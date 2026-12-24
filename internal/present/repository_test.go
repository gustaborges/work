package present

import (
	tea "charm.land/bubbletea/v2"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func repositoryFixture() *repositoryModel {
	m := newRepository(context.Background(), IO{}, RepositorySpec{})
	m.busy = false
	m.loaded = true
	m.data = RepositoryData{Roots: []string{"/projects"}, Policy: []string{"a@m/clone", "b@m/find", "disabled@m/hidden"}, Locators: []RepositoryLocator{{Ref: "a@m/clone", Name: "Alpha", Description: "Find local clones.", Source: "Included with Work"}, {Ref: "b@m/find", Name: "Beta", Description: "Find remote clones.", Source: "/plugins"}}}
	return m
}
func TestRepositoryNavigationAndDraft(t *testing.T) {
	m := repositoryFixture()
	m.Update(press("right"))
	m.Update(press("enter"))
	if m.page().kind != "edit" || len(m.draft) != 2 {
		t.Fatal("editor should contain only available locators")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown, Mod: tea.ModCtrl}))
	if m.draft[0] != "b@m/find" {
		t.Fatal("reorder failed")
	}
	m.Update(press("enter"))
	m.Update(press("esc"))
	if m.page().kind != "edit" || m.draft[0] != "b@m/find" {
		t.Fatal("review back lost draft")
	}
	m.Update(press("d"))
	m.Update(press("a"))
	m.Update(press("enter"))
	if m.page().kind != "edit" || len(m.draft) != 2 || m.page().cursor != 1 {
		t.Fatal("add should return focused on added locator")
	}
	m.Update(press("esc"))
	if m.page().kind != "root" {
		t.Fatal("editor back did not return to tab")
	}
	m.Update(press("enter"))
	if m.draft[0] != "a@m/clone" {
		t.Fatal("editor cancellation persisted draft")
	}
	m.Update(press("esc"))
	_, cmd := m.Update(press("esc"))
	if cmd == nil || cmd() != tea.Quit() {
		t.Fatal("root Esc should quit")
	}
}
func TestRepositoryDetailsAndViewport(t *testing.T) {
	for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 30}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			m := repositoryFixture()
			m.w, m.h = size[0], size[1]
			m.tab = 2
			m.Update(press("enter"))
			view := m.View().Content
			for _, want := range []string{"Alpha", "CLI settings", "Locator", "Search order", "To disable this locator, disable its plugin.", "Esc back"} {
				if !strings.Contains(view, want) {
					t.Errorf("missing %q in %s", want, view)
				}
			}
			for _, line := range strings.Split(view, "\n") {
				if DisplayWidth(line) > m.w {
					t.Fatal("overflow")
				}
			}
			if len(strings.Split(view, "\n")) > m.h {
				t.Fatal("height overflow")
			}
			m.Update(press("esc"))
			if m.tab != 2 || m.page().kind != "root" {
				t.Fatal("details back lost tab")
			}
		})
	}
}

func TestRepositoryShowsLongCollidingLocatorReferences(t *testing.T) {
	m := repositoryFixture()
	m.w, m.h = 60, 18
	longPlugin := strings.Repeat("a", 64)
	m.data.Locators[0].Ref = longPlugin + "@left/clone"
	m.data.Locators[1].Ref = longPlugin + "@right/clone"
	m.data.Locators[0].Name, m.data.Locators[1].Name = "Team clone", "Team clone"
	m.data.Policy = []string{m.data.Locators[0].Ref}
	m.tab = 1
	m.Update(press("enter"))
	if view := m.View().Content; !strings.Contains(view, "@left/clone") {
		t.Fatalf("editor obscured the focused reference: %s", view)
	}
	m.Update(press("a"))
	if view := m.View().Content; !strings.Contains(view, "@right/clone") {
		t.Fatalf("add picker obscured the focused reference: %s", view)
	}
}

func TestRepositoryApplyFailureAndRefresh(t *testing.T) {
	m := repositoryFixture()
	m.Update(press("enter"))
	m.page().input = "/new"
	m.spec.Apply = func(_ context.Context, edit RepositoryEdit) error {
		if edit.Kind != "root-add" || edit.Values[0] != "/new" || edit.Reviewed[0] != "/projects" {
			t.Fatal("incorrect mutation")
		}
		return errors.New("conflict: review again")
	}
	_, cmd := m.Update(press("enter"))
	m.Update(cmd())
	if m.page().kind != "form" || m.page().input != "/new" || m.problem == "" {
		t.Fatal("failure lost form")
	}
	m.spec.Apply = func(context.Context, RepositoryEdit) error { return nil }
	m.spec.Load = func(context.Context) (RepositoryData, error) {
		return RepositoryData{Roots: []string{"/projects", "/new"}}, nil
	}
	_, cmd = m.Update(press("enter"))
	m.Update(cmd())
	if m.page().kind != "root" || len(m.data.Roots) != 2 || m.notice == "" || !m.changed {
		t.Fatal("success did not refresh tab")
	}
}
func TestPropertyLinesCellAlignment(t *testing.T) {
	lines := propertyLines([]CatalogProperty{{"名", "wide 界 value"}, {"Locator", "a@m/long-component-name"}}, 25)
	if !strings.HasPrefix(lines[0], "名       ") {
		t.Fatalf("alignment: %q", lines)
	}
	for _, line := range lines {
		if DisplayWidth(line) > 25 {
			t.Fatalf("overflow: %q", line)
		}
	}
}

func TestRepositoryLongDetailsAndReviewScroll(t *testing.T) {
	m := repositoryFixture()
	m.w, m.h = 60, 18
	m.data.Locators[0].Ref = "a@m/" + strings.Repeat("long", 100)
	m.push("details", m.data.Locators[0].Ref)
	first := m.View().Content
	for range 15 {
		m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyPgDown}))
	}
	last := m.View().Content
	if first == last || !strings.Contains(last, "disable its plugin") || !strings.Contains(last, "Esc back") {
		t.Fatalf("details cannot scroll: key=%s offset=%d first=%s last=%s", tea.KeyPressMsg(tea.Key{Code: tea.KeyPgDown}).String(), m.page().bodyOffset, first, last)
	}
	m.back()
	m.push("edit", "")
	for range 50 {
		m.draft = append(m.draft, "b@m/find")
	}
	m.push("review", "")
	view := m.View().Content
	for _, want := range []string{"Cancel", "Apply order", "Esc back"} {
		if !strings.Contains(view, want) {
			t.Fatalf("review lost %s", want)
		}
	}
}

func TestRepositoryReorderKeys(t *testing.T) {
	for _, keys := range []struct {
		name     string
		up, down tea.KeyPressMsg
	}{
		{"alt-arrows", tea.KeyPressMsg(tea.Key{Code: tea.KeyUp, Mod: tea.ModAlt}), tea.KeyPressMsg(tea.Key{Code: tea.KeyDown, Mod: tea.ModAlt})},
		{"ctrl-arrows", tea.KeyPressMsg(tea.Key{Code: tea.KeyUp, Mod: tea.ModCtrl}), tea.KeyPressMsg(tea.Key{Code: tea.KeyDown, Mod: tea.ModCtrl})},
	} {
		t.Run(keys.name, func(t *testing.T) {
			m := repositoryFixture()
			m.tab = 1
			m.Update(press("enter"))
			m.Update(keys.up)
			if m.draft[0] != "a@m/clone" || m.page().cursor != 0 {
				t.Fatal("upper boundary moved")
			}
			m.Update(keys.down)
			if m.draft[0] != "b@m/find" || m.page().cursor != 1 {
				t.Fatal("down did not move focused locator")
			}
			m.Update(keys.down)
			if m.page().cursor != 1 || m.draft[0] != "b@m/find" {
				t.Fatal("lower boundary moved")
			}
			m.Update(keys.up)
			if m.draft[0] != "a@m/clone" || m.page().cursor != 0 {
				t.Fatal("up did not move focused locator")
			}
			m.Update(press("enter"))
			m.Update(keys.down)
			if m.draft[0] != "a@m/clone" {
				t.Fatal("reordered outside editor")
			}
			m.back()
			m.draft = nil
			m.Update(keys.down)
			m.Update(keys.up)
			if len(m.draft) != 0 {
				t.Fatal("empty order changed")
			}
		})
	}
}
