package work

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLinkDetailsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work-state.json")
	s, err := Decode([]byte(schemaExample))
	if err != nil {
		t.Fatal(err)
	}
	s.Work.BaseCommit = strings.Repeat("a", 40)
	now := time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)
	s.SetLink("scm.pull_request", "https://example.test/pr/1", false)
	s.RecordCheck("scm.pull_request", "#1", &LinkStatus{Text: "merged", Tone: ToneInfo, Final: true}, now)
	s.RecordCheck("github.issue", "", nil, now)
	if err := Write(path, s); err != nil {
		t.Fatal(err)
	}
	out, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	got := out.LinkDetails["scm.pull_request"]
	if out.Work.BaseCommit != s.Work.BaseCommit || got.Label != "#1" || got.Status == nil || *got.Status != (LinkStatus{Text: "merged", Tone: ToneInfo, Final: true}) || got.CheckedAt != "2026-12-23T20:00:00Z" {
		t.Fatalf("details = %+v", out.LinkDetails)
	}
	if nothing := out.LinkDetails["github.issue"]; nothing.Label != "" || nothing.Status != nil || nothing.CheckedAt == "" {
		t.Fatalf("an empty check = %+v", nothing)
	}
}

func TestSetLinkDropsDetailsAndPins(t *testing.T) {
	s := &State{}
	now := time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)
	s.SetLink("a.b", "one", true)
	if d := s.LinkDetails["a.b"]; !d.Pinned || d.CheckedAt != "" {
		t.Fatalf("manual value = %+v", d)
	}
	// Describing keeps the pin; a value nobody pinned loses it.
	s.RecordCheck("a.b", "#1", nil, now)
	if d := s.LinkDetails["a.b"]; !d.Pinned || d.Label != "#1" {
		t.Fatalf("described = %+v", d)
	}
	s.SetLink("a.b", "two", false)
	if _, ok := s.LinkDetails["a.b"]; ok || s.Links["a.b"] != "two" {
		t.Fatalf("replaced = %+v", s.LinkDetails)
	}
}

func TestValidateRejectsUnsafeDetails(t *testing.T) {
	for name, d := range map[string]LinkDetails{
		"long label":   {Label: strings.Repeat("x", 33)},
		"escape":       {Label: "#1\x1b[31m"},
		"newline":      {Status: &LinkStatus{Text: "a\nb", Tone: ToneInfo}},
		"empty status": {Status: &LinkStatus{Tone: ToneInfo}},
		"unknown tone": {Status: &LinkStatus{Text: "open", Tone: "pink"}},
		"bad time":     {CheckedAt: "yesterday"},
	} {
		s, err := Decode([]byte(schemaExample))
		if err != nil {
			t.Fatal(err)
		}
		s.LinkDetails = map[string]LinkDetails{"a.b": d}
		if err := s.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
