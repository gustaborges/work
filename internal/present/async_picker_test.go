package present

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func browser(t *testing.T, remote bool) browseModel {
	t.Helper()
	m := newBrowseModel(context.Background(), IO{In: strings.NewReader(""), UI: &strings.Builder{}}, BrowseSpec{
		Title:   "Backlog · app",
		Views:   []BrowseView{{Group: "GitHub", Label: "Open", RemoteSearch: remote}, {Group: "GitHub", Label: "Mine"}},
		Initial: 0,
		Load: func(context.Context, int, string, string) (BrowsePage, error) {
			return BrowsePage{}, nil
		},
	})
	m.open(0)
	return m
}

func browseSend(m browseModel, msg tea.Msg) browseModel {
	next, _ := m.Update(msg)
	return next.(browseModel)
}

func pageOf(next string, ids ...string) BrowsePage {
	p := BrowsePage{Next: next}
	for _, id := range ids {
		p.Items = append(p.Items, BrowseItem{ID: id, Code: "#" + id, Title: "Item " + id})
	}
	return p
}

func TestBrowseAppendsDeduplicatesAndKeepsRowsOnFailure(t *testing.T) {
	m := browser(t, false)
	m = browseSend(m, pageMsg{gen: m.gen, page: pageOf("c1", "1", "2")})
	m = browseSend(m, press("down"))
	if !m.loading {
		t.Fatal("nearing the end loads the next page")
	}
	m = browseSend(m, pageMsg{gen: m.gen, cursor: "c1", err: errors.New("offline")})
	if len(m.rows) != 2 || m.focusedID() != "2" || !strings.Contains(m.View().Content, "offline") || !strings.Contains(m.View().Content, "Retry") {
		t.Fatalf("rows kept with a retry: %d %q\n%s", len(m.rows), m.focusedID(), m.View().Content)
	}
	m = browseSend(m, press("r"))
	m = browseSend(m, pageMsg{gen: m.gen, cursor: "c1", page: pageOf("c1", "2", "3")})
	if len(m.rows) != 3 || m.next != "" || m.failed == "" {
		t.Fatalf("repeated identities and continuations: rows=%d next=%q", len(m.rows), m.next)
	}
}

func TestBrowseDropsStaleRepliesAndFiltersLocally(t *testing.T) {
	m := browser(t, true)
	stale := m.gen
	m = browseSend(m, press("/"))
	m = browseSend(m, press("x"))
	m = browseSend(m, pageMsg{gen: stale, page: pageOf("", "1")})
	if len(m.rows) != 0 {
		t.Fatal("a reply for a previous search was applied")
	}

	m = browser(t, false)
	m = browseSend(m, pageMsg{gen: m.gen, page: pageOf("c1", "1", "2")})
	m = browseSend(m, press("/"))
	m = browseSend(m, press("9"))
	view := m.View().Content
	if len(m.visible()) != 0 || !strings.Contains(view, "loaded items only") || !strings.Contains(view, "Load more") {
		t.Fatal(view)
	}
}

func TestBrowsePickerAndEscape(t *testing.T) {
	m := browser(t, false)
	m = browseSend(m, pageMsg{gen: m.gen, page: pageOf("", "1")})
	m = browseSend(m, press("tab"))
	if !m.picking || !strings.Contains(m.View().Content, "GitHub") {
		t.Fatal(m.View().Content)
	}
	m = browseSend(m, press("esc"))
	if m.picking || len(m.rows) != 1 {
		t.Fatal("Esc restores the previous list")
	}
	m = browseSend(m, press("enter"))
	if m.result == nil || m.result.Item.ID != "1" {
		t.Fatalf("%+v", m.result)
	}
}

func TestBrowseFitsSmallTerminals(t *testing.T) {
	m := browser(t, false)
	m = browseSend(m, tea.WindowSizeMsg{Width: 40, Height: 12})
	m = browseSend(m, pageMsg{gen: m.gen, page: pageOf("c1", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12")})
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) > 12 {
		t.Fatalf("%d lines", len(lines))
	}
	for _, l := range lines {
		if DisplayWidth(l) > 40 {
			t.Errorf("too wide: %q", l)
		}
	}
	if !strings.Contains(m.View().Content, "Back") {
		t.Error("controls must stay visible")
	}
}

func TestBrowseRefreshesAfterARepeatedContinuation(t *testing.T) {
	m := browser(t, false)
	m = browseSend(m, pageMsg{gen: m.gen, page: pageOf("c1", "1", "2")})
	m = browseSend(m, press("down"))
	m = browseSend(m, pageMsg{gen: m.gen, cursor: "c1", err: errors.New("offline")})
	m = browseSend(m, press("r"))
	m = browseSend(m, pageMsg{gen: m.gen, cursor: "c1", page: pageOf("c1", "3")})
	if !strings.Contains(m.View().Content, "Refresh") {
		t.Fatal(m.View().Content)
	}
	gen := m.gen
	if m = browseSend(m, press("r")); m.gen == gen {
		t.Fatal("r did not refresh the view")
	}
}
