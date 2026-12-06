package extension

import (
	"slices"
	"strings"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/semconv"
)

func manualProviders(reg *registry.Registry, role string) []registry.Component {
	var out []registry.Component
	if role != plugin.RoleLinker && role != plugin.RoleImporter {
		return out
	}
	for _, c := range reg.Effective().Extensions(role) {
		if c.Manual == nil || strings.TrimSpace(c.Manual.DisplayName) == "" {
			continue
		}
		if role == plugin.RoleLinker && semconv.ValidatePublished(c.Provider.Plugin, c.Key) != nil {
			continue
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b registry.Component) int { return strings.Compare(a.QualifiedName(), b.QualifiedName()) })
	return out
}

// ManualCandidates returns static manual choices. Link association never uses
// discovery inputs, runtime, event subscriptions or Starter restrictions.
func ManualCandidates(reg *registry.Registry, role string, s Subject) []Decision {
	var out []Decision
	for _, c := range manualProviders(reg, role) {
		d := Decision{Component: c}
		if role == plugin.RoleImporter {
			inputs, missing, err := ResolveInputs(reg, c.Provider, c.Inputs, s)
			if err != nil || len(missing) != 0 {
				continue
			}
			d.Inputs = inputs
		}
		out = append(out, d)
	}
	return out
}

// Requirement is one required input of a manual Importer and whether the
// current Work satisfies it.
type Requirement struct {
	// Input is the declared "<source>:<key>" spelling.
	Input string
	Met   bool
}

// ManualEvaluation explains why a manual Importer can or cannot run.
type ManualEvaluation struct {
	Component registry.Component
	// Enabled reports the providing package's retained enablement.
	Enabled bool
	// Requirements lists the required inputs in declaration order. Optional
	// inputs never block an Importer and are left out.
	Requirements []Requirement
}

// Eligible reports whether the Importer can run now.
func (e ManualEvaluation) Eligible() bool {
	return e.Enabled && !slices.ContainsFunc(e.Requirements, func(r Requirement) bool { return !r.Met })
}

// ManualEvaluations reports every installed manual Importer, including those of
// disabled packages, with the criteria it must meet for s. The result is sorted
// by qualified identity and the eligible entries are exactly ManualCandidates.
// reg is the raw installed registry; nothing is executed.
func ManualEvaluations(reg *registry.Registry, s Subject) []ManualEvaluation {
	var out []ManualEvaluation
	for _, c := range reg.Extensions(plugin.RoleImporter) {
		if c.Manual == nil || strings.TrimSpace(c.Manual.DisplayName) == "" {
			continue
		}
		e := ManualEvaluation{Component: c, Enabled: reg.PackageEnabled(c.Provider)}
		for _, raw := range c.Inputs {
			in, err := plugin.ParseInput(raw)
			if err != nil {
				e.Requirements = append(e.Requirements, Requirement{Input: raw})
				continue
			}
			if in.Optional {
				continue
			}
			// Against the raw registry, as ResolveInputs does at run time: a
			// qualified key may name a package that is itself disabled while its
			// saved value is still readable. Enablement is checked separately.
			_, found := lookup(reg, c.Provider, in, s)
			e.Requirements = append(e.Requirements, Requirement{Input: raw, Met: found})
		}
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b ManualEvaluation) int {
		return strings.Compare(a.Component.QualifiedName(), b.Component.QualifiedName())
	})
	return out
}

// ResolveManual resolves identity before any importer input filtering, so a
// bare ambiguous name never silently selects the provider whose inputs exist.
func ResolveManual(reg *registry.Registry, role, reference string) (registry.Component, error) {
	var matches []registry.Component
	for _, c := range manualProviders(reg, role) {
		if reference == c.QualifiedName() || (!strings.Contains(reference, "/") && reference == c.Name) {
			matches = append(matches, c)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		names := make([]string, len(matches))
		for i, c := range matches {
			names[i] = c.QualifiedName()
		}
		return registry.Component{}, diag.Newf(diag.ManualComponentAmbiguous, "manual component %q is ambiguous; choose %s", reference, strings.Join(names, ", "))
	}
	return registry.Component{}, diag.Newf(diag.ManualComponentUnavailable, "manual %s %q is unavailable; install or enable a package declaring that manual component", role, reference)
}
