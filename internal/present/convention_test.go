package present

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/gustaborges/work/internal/present/theme"
)

func conventionFixture() *conventionModel {
	return newConvention(context.Background(), IO{}, ConventionSpec{Repository: "acme/work", Current: "a@m/feature", Available: true, Options: []ConventionOption{
		{Ref: "a@m/feature", Name: "feature", Source: "/plugins/team", Patterns: []string{"feature/{slug}", "fix/{slug}"}},
		{Ref: "b@m/plain", Name: "plain", Source: "Included with Work", Patterns: []string{"{slug}"}},
	}})
}
func TestConventionBackAndCurrent(t *testing.T) {
	m := conventionFixture()
	if !strings.Contains(m.View().Content, "Current") || !strings.Contains(m.View().Content, "a@m") {
		t.Fatal("current choice not distinguished")
	}
	m.Update(press("enter"))
	if !m.review || !strings.Contains(m.View().Content, "Current convention") || strings.Contains(m.View().Content, "Use convention") {
		t.Fatal("current should open read-only details")
	}
	m.Update(press("down"))
	m.Update(press("enter"))
	if m.review || m.saved {
		t.Fatal("current detail should return without saving")
	}
	m.Update(press("down"))
	m.Update(press("enter"))
	if !m.review || m.choice != 0 {
		t.Fatal("confirmation must default to Cancel")
	}
	m.Update(press("enter"))
	if m.review || m.cursor != 1 {
		t.Fatal("Cancel must preserve picker position")
	}
	m.Update(press("enter"))
	m.Update(press("down"))
	m.Update(press("esc"))
	m.Update(press("enter"))
	if m.choice != 0 {
		t.Fatal("reopening must reset confirmation")
	}
	m.Update(press("esc"))
	_, cmd := m.Update(press("esc"))
	if cmd == nil || cmd() != tea.Quit() {
		t.Fatal("picker escape should exit")
	}
}
func TestConventionSaveAndFailure(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(fmt.Sprint(failure), func(t *testing.T) {
			m := conventionFixture()
			calls := 0
			m.spec.Apply = func(_ context.Context, ref string) error {
				calls++
				if ref != "b@m/plain" {
					t.Fatal(ref)
				}
				if failure {
					return errors.New("conflict")
				}
				return nil
			}
			m.Update(press("down"))
			m.Update(press("enter"))
			m.Update(press("down"))
			_, cmd := m.Update(press("enter"))
			if !m.busy || calls != 0 {
				t.Fatal("write must execute asynchronously")
			}
			m.Update(press("esc"))
			m.Update(press("ctrl+c"))
			m.Update(press("up"))
			if m.cancelled || m.cursor != 1 || !m.review {
				t.Fatal("keys changed a pending write")
			}
			_, quit := m.Update(cmd())
			if calls != 1 || m.saved == failure || (m.fatal != nil) != failure || quit == nil {
				t.Fatal("incorrect write outcome")
			}
		})
	}
}
func TestConventionLiteralPatternsAndViewport(t *testing.T) {
	for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 30}} {
		m := conventionFixture()
		m.w, m.h = size[0], size[1]
		for i := 0; i < 35; i++ {
			m.spec.Options = append(m.spec.Options, ConventionOption{Ref: fmt.Sprint(i), Name: fmt.Sprint(i), Patterns: []string{"feature/{slug}"}})
		}
		m.Update(press("end"))
		picker := m.View().Content
		offset := m.offset
		m.Update(press("enter"))
		m.View()
		m.Update(press("esc"))
		m.View()
		if m.offset != offset {
			t.Fatal("back lost scroll")
		}
		for _, view := range []string{picker, m.View().Content} {
			assertConventionBounds(t, view, m.w, m.h)
			if !strings.Contains(ansi.Strip(view), "Esc exit") || strings.Contains(view, "feature/{slug}") {
				t.Fatal(view)
			}
		}
		m.Update(press("enter"))
		view := m.View().Content
		if !strings.Contains(view, "Branch patterns") || !strings.Contains(view, "feature/{slug}") || strings.Contains(view, "tui-revamp") {
			t.Fatal(view)
		}
		assertConventionBounds(t, view, m.w, m.h)
	}
}
func assertConventionBounds(t *testing.T, s string, w, h int) {
	t.Helper()
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		t.Fatal("height overflow")
	}
	for _, l := range lines {
		if DisplayWidth(l) > w {
			t.Fatalf("width overflow: %q", l)
		}
	}
}
func TestConventionEmptyUnavailableAndCancellation(t *testing.T) {
	m := conventionFixture()
	m.spec.Options = nil
	m.spec.Available = false
	view := m.View().Content
	if !strings.Contains(view, "unavailable") || !strings.Contains(view, "No available conventions") {
		t.Fatal(view)
	}
	m.Update(press("enter"))
	if m.review {
		t.Fatal("empty list activated")
	}
	_, cmd := m.Update(press("ctrl+c"))
	if !m.cancelled || cmd == nil {
		t.Fatal("cancel did not quit")
	}
}
func TestConventionLongPatternsAndDuplicateNames(t *testing.T) {
	m := conventionFixture()
	m.w, m.h = 60, 18
	m.spec.Options[1].Name = "feature"
	if !strings.Contains(m.View().Content, "b@m") || !strings.Contains(m.View().Content, "a@m") {
		t.Fatal("duplicate name lacks provider")
	}
	m.spec.Options[1].Patterns = []string{strings.Repeat("long/", 100) + "{slug}", "fix/{slug}"}
	m.Update(press("down"))
	m.Update(press("enter"))
	first := m.View().Content
	for range 50 {
		m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyPgDown}))
	}
	last := m.View().Content
	if first == last || !strings.Contains(last, "fix/{slug}") || !strings.Contains(last, "Use convention") || !strings.Contains(last, "Esc back") {
		t.Fatalf("details did not scroll: %s", last)
	}
	assertConventionBounds(t, last, m.w, m.h)
}

func TestConventionThemeAndLongCurrent(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, color := range []bool{false, true} {
			m := conventionFixture()
			m.w, m.h = 60, 18
			m.th = theme.New(theme.Capability{ColorEnabled: color, Profile: colorprofile.ANSI256}, dark)
			m.spec.Options[0].Name = strings.Repeat("long", 40)
			view := m.View().Content
			if !strings.Contains(view, "Current") || !strings.Contains(ansi.Strip(view), "Esc exit") {
				t.Fatal(view)
			}
			if !color && strings.Contains(view, "\x1b[") {
				t.Fatal("monochrome has ANSI styles")
			}
			assertConventionBounds(t, view, m.w, m.h)
		}
	}
}

func TestConventionDetailsExposeSourceWithoutListPreviews(t *testing.T) {
	m := conventionFixture()
	m.w, m.h = 60, 18
	m.spec.Options[1].Name = m.spec.Options[0].Name
	picker := m.View().Content
	for _, want := range []string{"Convention", "Plugin", "State", "a@m", "b@m", "Current", "Enter details"} {
		if !strings.Contains(picker, want) {
			t.Fatalf("missing %q: %s", want, picker)
		}
	}
	if strings.Contains(picker, "{slug}") || strings.Contains(picker, "/plugins/team") {
		t.Fatal("list contains detail content")
	}
	m.Update(press("enter"))
	detail := m.View().Content
	for _, want := range []string{"a@m/feature", "Marketplace", "Source", "/plugins/team", "feature/{slug}", "Current convention", "Esc back"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("missing %q: %s", want, detail)
		}
	}
	if strings.Contains(detail, "Use convention") {
		t.Fatal("current convention offers save")
	}
	assertConventionBounds(t, detail, 60, 18)
}
