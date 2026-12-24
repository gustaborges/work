package extension

import (
	"slices"
	"testing"

	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/semconv"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/tests/fixtures/installfx"
)

var starterComp = registry.Component{Provider: installfx.P("acme"), Name: "pr-starter", Role: registry.RoleStarter, Entrypoint: "s"}

func subject(mode string, links map[string]string, meta map[string]any) Subject {
	st := &work.State{
		Work: work.WorkSection{
			ID: "W1", Slug: "s", StartMode: mode, Branch: "b", BaseBranch: "main",
		},
		Meta:  meta,
		Links: links,
	}
	if mode == work.StartModeContribution {
		st.Work.Slug = ""
	}
	if st.Meta == nil {
		st.Meta = map[string]any{}
	}
	if st.Links == nil {
		st.Links = map[string]string{}
	}
	return Subject{State: st, WorktreePath: "/w/worktree", Starter: starterComp}
}

func linker(name string, automatic bool, on []plugin.Subscription, inputs ...string) registry.Component {
	return registry.Component{
		Provider: installfx.P("acme"), Name: name, Role: plugin.RoleLinker, Key: "scm.pull_request", Entrypoint: "e",
		Discover: &plugin.Discover{Automatic: automatic, On: on}, Inputs: inputs,
	}
}

func importer(name string, on []plugin.Subscription, inputs ...string) registry.Component {
	return registry.Component{Provider: installfx.P("acme"), Name: name, Role: plugin.RoleImporter, On: on, Inputs: inputs, Entrypoint: "e"}
}

var startFinalized = []plugin.Subscription{{Event: plugin.EventStartFinalized}}

func names(ds []Decision) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Component.QualifiedName())
	}
	return out
}

func TestEligibleTruthTable(t *testing.T) {
	cases := []struct {
		name string
		comp registry.Component
		subj Subject
		want bool
	}{
		{"automatic linker, no restriction", linker("l", true, startFinalized, "work:worktree_path"), subject("new", nil, nil), true},
		{"linker not automatic", linker("l", false, startFinalized), subject("new", nil, nil), false},
		{"linker automatic without on", linker("l", true, nil), subject("new", nil, nil), false},
		{"linker without a key is inert", registry.Component{Provider: installfx.P("acme"), Name: "l", Role: plugin.RoleLinker,
			Discover: &plugin.Discover{Automatic: true, On: startFinalized}}, subject("new", nil, nil), false},
		{"legacy linker without activation data", registry.Component{Provider: installfx.P("acme"), Name: "l", Role: plugin.RoleLinker}, subject("new", nil, nil), false},
		{"other event", linker("l", true, []plugin.Subscription{{Event: "start:other"}}), subject("new", nil, nil), false},
		{"restricted by bare name, matches", importer("i", []plugin.Subscription{{Event: plugin.EventStartFinalized, Starters: []string{"pr-starter"}}}), subject("new", nil, nil), true},
		{"restricted by qualified reference, matches", importer("i", []plugin.Subscription{{Event: plugin.EventStartFinalized, Starters: []string{"acme@m/pr-starter"}}}), subject("new", nil, nil), true},
		{"restricted by qualified reference, other provider", importer("i", []plugin.Subscription{{Event: plugin.EventStartFinalized, Starters: []string{"other@m/pr-starter"}}}), subject("new", nil, nil), false},
		{"restricted to another starter", importer("i", []plugin.Subscription{{Event: plugin.EventStartFinalized, Starters: []string{"else"}}}), subject("new", nil, nil), false},
		{"any listed starter matches", importer("i", []plugin.Subscription{{Event: plugin.EventStartFinalized, Starters: []string{"else", "pr-starter"}}}), subject("new", nil, nil), true},
		{"importer without on", importer("i", nil), subject("new", nil, nil), false},
		{"required link present", importer("i", startFinalized, "link:scm.pull_request"), subject("new", map[string]string{"scm.pull_request": "u"}, nil), true},
		{"required link absent", importer("i", startFinalized, "link:scm.pull_request"), subject("new", nil, nil), false},
		{"optional link absent", importer("i", startFinalized, "link:scm.pull_request:optional"), subject("new", nil, nil), true},
		{"required meta present", importer("i", startFinalized, "meta:scm.pull_request.number"), subject("new", nil, map[string]any{"scm.pull_request.number": 1}), true},
		{"required meta absent", importer("i", startFinalized, "meta:scm.pull_request.number"), subject("new", nil, nil), false},
		{"required slug in new mode", importer("i", startFinalized, "work:slug"), subject("new", nil, nil), true},
		{"required slug in contribution mode", importer("i", startFinalized, "work:slug"), subject("contribution", nil, nil), false},
		{"optional slug in contribution mode", importer("i", startFinalized, "work:slug:optional"), subject("contribution", nil, nil), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := installfx.Reg(nil, tc.comp, starterComp)
			got := Eligible(reg, tc.comp.Role, plugin.EventStartFinalized, tc.subj)
			if (len(got) == 1) != tc.want {
				t.Fatalf("eligible = %v, want %v", names(got), tc.want)
			}
		})
	}
}

func TestEligibleOnlyReturnsTheAskedRole(t *testing.T) {
	reg := installfx.Reg(nil, linker("l", true, startFinalized), importer("i", startFinalized), starterComp)
	if got := names(Eligible(reg, plugin.RoleLinker, plugin.EventStartFinalized, subject("new", nil, nil))); !slices.Equal(got, []string{"acme@m/l"}) {
		t.Errorf("linkers = %v", got)
	}
	if got := names(Eligible(reg, plugin.RoleImporter, plugin.EventStartFinalized, subject("new", nil, nil))); !slices.Equal(got, []string{"acme@m/i"}) {
		t.Errorf("importers = %v", got)
	}
	if got := Eligible(reg, plugin.RoleStarter, plugin.EventStartFinalized, subject("new", nil, nil)); len(got) != 0 {
		t.Errorf("starters = %v, want none", names(got))
	}
}

func TestEligibleOrderIsBytewiseAndIgnoresRegistryOrder(t *testing.T) {
	mk := func(plugin, name string) registry.Component {
		c := linker(name, true, startFinalized)
		c.Provider = installfx.P(plugin)
		return c
	}
	comps := []registry.Component{mk("b", "z"), mk("a", "linker2"), mk("a", "linker"), mk("B", "x")}
	want := []string{"B@m/x", "a@m/linker", "a@m/linker2", "b@m/z"}
	for range 3 {
		reg := installfx.Reg(nil, slices.Clone(comps)...)
		if got := names(Eligible(reg, plugin.RoleLinker, plugin.EventStartFinalized, subject("new", nil, nil))); !slices.Equal(got, want) {
			t.Fatalf("order = %v, want %v", got, want)
		}
		slices.Reverse(comps)
	}
}

func TestEligibleDeliversOnlyResolvedInputsByBareKey(t *testing.T) {
	c := importer("i", startFinalized,
		"link:scm.pull_request", "work:start_mode:optional", "work:slug:optional",
		"meta:scm.pull_request.number:optional", "meta:missing.key:optional")
	reg := installfx.Reg(nil, c)
	subj := subject("contribution", map[string]string{"scm.pull_request": "https://x"}, map[string]any{"scm.pull_request.number": float64(7)})

	got := Eligible(reg, plugin.RoleImporter, plugin.EventStartFinalized, subj)
	if len(got) != 1 {
		t.Fatalf("eligible = %v", names(got))
	}
	want := map[string]any{
		"scm.pull_request":        "https://x",
		"start_mode":              "contribution",
		"scm.pull_request.number": float64(7),
	}
	if len(got[0].Inputs) != len(want) {
		t.Fatalf("inputs = %v, want %v", got[0].Inputs, want)
	}
	for k, v := range want {
		if got[0].Inputs[k] != v {
			t.Errorf("inputs[%q] = %v, want %v", k, got[0].Inputs[k], v)
		}
	}
}

func TestEligibleWorkFacts(t *testing.T) {
	c := linker("l", true, startFinalized,
		"work:worktree_path", "work:start_mode", "work:branch", "work:base_branch", "work:slug")
	reg := installfx.Reg(nil, c)
	got := Eligible(reg, plugin.RoleLinker, plugin.EventStartFinalized, subject("new", nil, nil))
	if len(got) != 1 {
		t.Fatal("not eligible")
	}
	want := map[string]any{"worktree_path": "/w/worktree", "start_mode": "new", "branch": "b", "base_branch": "main", "slug": "s"}
	for k, v := range want {
		if got[0].Inputs[k] != v {
			t.Errorf("inputs[%q] = %v, want %v", k, got[0].Inputs[k], v)
		}
	}
}

func TestBaseCommitFactIsAbsentUntilRecorded(t *testing.T) {
	reg := installfx.Reg(nil, linker("l", true, startFinalized, "work:base_commit:optional"))
	subj := subject("new", nil, nil)
	got := Eligible(reg, plugin.RoleLinker, plugin.EventStartFinalized, subj)
	if len(got) != 1 || len(got[0].Inputs) != 0 {
		t.Fatalf("a Work without a base commit got %+v", got)
	}
	subj.State.Work.BaseCommit = "0123456789012345678901234567890123456789"
	got = Eligible(reg, plugin.RoleLinker, plugin.EventStartFinalized, subj)
	if len(got) != 1 || got[0].Inputs["base_commit"] != subj.State.Work.BaseCommit {
		t.Fatalf("inputs = %+v", got)
	}
}

func TestEligibleIsPure(t *testing.T) {
	c := importer("i", startFinalized, "link:scm.pull_request")
	subj := subject("new", map[string]string{"scm.pull_request": "u"}, nil)
	reg := installfx.Reg(nil, c)
	Eligible(reg, plugin.RoleImporter, plugin.EventStartFinalized, subj)
	if len(subj.State.Links) != 1 || len(reg.Components) != 1 {
		t.Errorf("Eligible mutated its arguments")
	}
}

func TestDisabledExtensionsExcluded(t *testing.T) {
	r := installfx.Reg([]string{"acme"}, importer("one", startFinalized), linker("two", true, startFinalized))
	for _, role := range []string{plugin.RoleImporter, plugin.RoleLinker} {
		if got := Eligible(r, role, plugin.EventStartFinalized, subject("new", nil, nil)); len(got) != 0 {
			t.Fatalf("%+v", got)
		}
		installfx.SetPackageEnabled(r, "acme", true)
		if got := Eligible(r, role, plugin.EventStartFinalized, subject("new", nil, nil)); len(got) != 1 {
			t.Fatal("an enabled provider must be eligible")
		}
		installfx.SetPackageEnabled(r, "acme", false)
	}
	// A component whose package is not installed is never eligible.
	orphan := installfx.Reg(nil, importer("one", startFinalized))
	orphan.Packages = nil
	if got := Eligible(orphan, plugin.RoleImporter, plugin.EventStartFinalized, subject("new", nil, nil)); len(got) != 0 {
		t.Fatalf("ownerless component was eligible: %+v", got)
	}
}

func TestResolveInputsTypedPresenceAndMissing(t *testing.T) {
	acme := installfx.P("acme")
	stored := func(local string) string { return semconv.StorageKey(acme, installfx.RegistrationID("m"), local) }
	s := subject("new", nil, map[string]any{stored("null"): nil, stored("number"): float64(42)})
	reg := installfx.Reg(nil, importer("one", startFinalized))
	inputs, missing, err := ResolveInputs(reg, acme, []string{"work:worktree_path", "work:start_mode", "work:branch", "work:base_branch", "work:slug", "meta:plugin.acme.null:optional", "meta:plugin.acme.number", "meta:plugin.acme.absent:optional", "link:z.missing", "link:a.missing"}, s)
	if err != nil || !slices.Equal(missing, []string{"link:a.missing", "link:z.missing"}) {
		t.Fatal(missing, err)
	}
	if len(inputs) != 7 || inputs["plugin.acme.number"] != float64(42) {
		t.Fatal(inputs)
	}
	if v, ok := inputs["plugin.acme.null"]; !ok || v != nil {
		t.Fatal(inputs)
	}
	if _, _, err := ResolveInputs(reg, acme, []string{"invalid"}, s); err == nil {
		t.Fatal("malformed declaration accepted")
	}
}

func TestKnownLinkPresenceSuppressesOnlyStartLinkers(t *testing.T) {
	c := linker("l", true, startFinalized)
	reg := installfx.Reg(nil, c)
	for _, links := range []map[string]string{nil, {}, {"scm.pull_request": ""}, {"scm.pull_request": "known"}} {
		s := subject("new", links, nil)
		_, present := links[c.Key]
		if got := Eligible(reg, plugin.RoleLinker, plugin.EventStartFinalized, s); (len(got) == 0) != present {
			t.Fatal(got, links)
		}
		if present && Applicable(reg, plugin.EventStartFinalized, s) {
			t.Fatal("known linker applicable")
		}
	}
	c.Discover.On = []plugin.Subscription{{Event: "other"}}
	reg = installfx.Reg(nil, c)
	if len(Eligible(reg, plugin.RoleLinker, "other", subject("new", map[string]string{c.Key: "known"}, nil))) != 1 {
		t.Fatal("other event changed")
	}
}
