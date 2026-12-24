package backlog

import (
	"encoding/json"
	"testing"

	"github.com/gustaborges/work/internal/backlogstate"
)

func TestSchemaDefaultsOverlayAndRejections(t *testing.T) {
	s, err := ParseSchema(json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"a":{"type":"string","default":"x"},"b":{"type":"array","items":{"type":"integer"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Apply(json.RawMessage(`{"b":[1]}`), json.RawMessage(`{"b":[2]}`))
	if err != nil || string(got) != `{"a":"x","b":[2]}` {
		t.Fatalf("%s %v", got, err)
	}
	for _, bad := range []string{`{"c":1}`, `{"a":1}`, `{"b":[1.5]}`, `{"a":"1","a":"2"}`, `[]`, `{} {}`} {
		if _, err := s.Apply(json.RawMessage(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, bad := range []string{`{"type":"string"}`, `{"type":"object"}`, `{"type":"object","additionalProperties":false,"$ref":"x"}`,
		`{"type":"object","additionalProperties":false,"properties":{"a":{"type":"string","default":1}}}`} {
		if _, err := ParseSchema(json.RawMessage(bad)); err == nil {
			t.Errorf("accepted schema %s", bad)
		}
	}
	none, _ := ParseSchema(nil)
	if _, err := none.Apply(json.RawMessage(`{"a":1}`)); err == nil {
		t.Error("an undeclared schema accepts only {}")
	}
}

func TestInitialPrefersLastUsedThenPreferred(t *testing.T) {
	ref := func(v string) backlogstate.ViewRef { return backlogstate.ViewRef{View: v} }
	views := []View{{Ref: ref("a")}, {Ref: ref("b")}}
	a, b, gone := ref("a"), ref("b"), ref("gone")
	for _, tc := range []struct {
		rec  backlogstate.Record
		want int
	}{
		{backlogstate.Record{}, -1},
		{backlogstate.Record{Preferred: &b}, 1},
		{backlogstate.Record{Preferred: &b, LastUsed: &a}, 0},
		{backlogstate.Record{Preferred: &b, LastUsed: &gone}, 1},
	} {
		if got := Initial(views, tc.rec); got != tc.want {
			t.Errorf("%+v: %d, want %d", tc.rec, got, tc.want)
		}
	}
	if Initial(views[:1], backlogstate.Record{}) != 0 {
		t.Error("the only view opens directly")
	}
}
