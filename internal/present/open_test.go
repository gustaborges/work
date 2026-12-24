package present

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const openAddress = "https://github.com/organisation/repository/pull/12345"

func TestSelectOpensTheFocusedLink(t *testing.T) {
	var opened []string
	options := workOptions()
	options[0].Column.URL = "https://old"
	m := newSelectModel(IO{}, SelectSpec[string]{
		Title: "Resume", Filterable: true, Options: options,
		Open: func(u string) string { opened = append(opened, u); return "the link is\n" + u },
	})
	m.w, m.h = 40, 20
	var step stepModel = m
	if !strings.Contains(stepBody(step), "open link") {
		t.Fatalf("no hint:\n%s", stepBody(step))
	}
	step, _ = feed(step, RowUpdate{ID: "a", Column: Column{URL: openAddress}})
	step, cmd := step.Update(press("o"))
	step, _ = step.Update(cmd())
	// A narrow screen wraps the address; nothing of it is lost.
	body := ansi.Strip(step.body(40, 20))
	if len(opened) != 1 || opened[0] != openAddress || !strings.Contains(strings.ReplaceAll(body, "\n", ""), openAddress) {
		t.Fatalf("opened %q\n%s", opened, body)
	}
	step, _ = feed(step, press("down"), press("down"))
	if strings.Contains(stepBody(step), "the link is") {
		t.Fatal("the notice outlived the next key")
	}
	step, cmd = step.Update(press("o"))
	if cmd != nil || !strings.Contains(stepBody(step), "no link to open") {
		t.Fatalf("row without a link:\n%s", stepBody(step))
	}
	step, _ = feed(step, press("/"), press("o"))
	if len(opened) != 1 || !strings.Contains(stepBody(step), "/ o") {
		t.Fatalf("filtering must take the letter:\n%s", stepBody(step))
	}
}

func TestPickerOpensTheFocusedLink(t *testing.T) {
	spec := pickerListSpec(3)
	for i := range spec.Items {
		spec.Items[i].Meta = "now • branch"
		spec.Items[i].Column = &Column{}
	}
	spec.Items[0].Column.URL = openAddress
	var opened []string
	spec.Open = func(u string) string { opened = append(opened, u); return "opened badly" }
	m := pickerFixture(t, spec)
	m.Update(tea.WindowSizeMsg{Width: 70, Height: 16})
	requireContains(t, screenOf(m), "open link")

	_, cmd := m.Update(press("o"))
	m.Update(cmd())
	requireContains(t, screenOf(m), "opened badly")
	if got := strings.Count(screenOf(m), "\n") + 1; got > 16 {
		t.Fatalf("%d lines on a 16-line screen", got)
	}
	keys(m, "down")
	if strings.Contains(screenOf(m), "opened badly") {
		t.Fatal("the notice outlived the next key")
	}
	keys(m, "o")
	requireContains(t, screenOf(m), "no link to open")
	keys(m, "up", "i", "o")
	if len(opened) != 1 {
		t.Fatalf("opened %q", opened)
	}
}
