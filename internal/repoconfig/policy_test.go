package repoconfig

import (
	"slices"
	"testing"

	"github.com/gustaborges/work/internal/config"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/registry"
)

func TestReplaceVisiblePolicy(t *testing.T) {
	a, b, c := ref("a", "clone"), ref("b", "clone"), ref("c", "clone")
	disabled, missing, removed := ref("off", "clone"), ref("gone", "clone"), ref("a", "removed")
	legacy := "old/clone"
	reg := regOf([]string{"off"}, locatorComponent("a", "clone"), locatorComponent("b", "clone"), locatorComponent("c", "clone"), locatorComponent("off", "clone"))
	previous := []string{missing, a, disabled, b, removed, legacy}
	for _, test := range []struct {
		name     string
		reviewed []string
		draft    []string
		want     []string
		exit     int
	}{
		{"unchanged", []string{a, b}, []string{a, b}, previous, 0},
		{"reorder and add", []string{a, b}, []string{b, a, c}, []string{missing, b, disabled, a, removed, legacy, c}, 0},
		{"remove all visible", []string{a, b}, nil, []string{missing, disabled, removed, legacy}, 0},
		{"reviewed availability changed", []string{a, disabled, b}, []string{a, b}, previous, 53},
		{"selected locator unavailable", []string{a, b}, []string{a, disabled}, previous, 53},
		{"duplicate selection", []string{a, b}, []string{a, a}, previous, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.RepositoryResolution.Locators = slices.Clone(previous)
			err := ReplaceVisiblePolicy(cfg, reg, test.reviewed, test.draft)
			if code := diag.ExitCode(err); code != test.exit {
				t.Fatalf("exit %d, want %d (error: %v)", code, test.exit, err)
			}
			if got := cfg.RepositoryResolution.Locators; !slices.Equal(got, test.want) {
				t.Fatalf("policy %v, want %v", got, test.want)
			}
		})
	}
}

func TestLocatorReasonPrecedence(t *testing.T) {
	reg := regOf([]string{"disabled"},
		registry.Component{Provider: prov("disabled"), Name: "wrong", Role: "starter", Entrypoint: "w"},
		locatorComponent("disabled", "clone"),
		locatorComponent("enabled", "clone"),
	)
	for ref, want := range map[string]string{
		ref("missing", "clone"):  "package-missing",
		ref("disabled", "none"):  "component-missing",
		ref("disabled", "wrong"): "role-changed",
		ref("disabled", "clone"): "package-disabled",
		ref("enabled", "clone"):  "",
		"disabled/clone":         "reference-invalid", // the retired alias form is not a reference
		"clone":                  "reference-invalid",
	} {
		state, reason := LocatorState(reg, ref)
		got := ""
		if reason != nil {
			got = *reason
		}
		if got != want || (state == "available") != (want == "") {
			t.Fatalf("%s: %s %v", ref, state, reason)
		}
	}
}
