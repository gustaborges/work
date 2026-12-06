package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/gustaborges/work/internal/extension"
	"github.com/gustaborges/work/internal/plugin"
	"github.com/gustaborges/work/internal/pluginadmin"
	"github.com/gustaborges/work/internal/present"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/workcontext"
)

// chooseImporters opens the importer picker and returns the accepted
// components. A non-empty direct opens the review of that eligible importer
// without showing the list.
func chooseImporters(ctx context.Context, pio present.IO, current workcontext.Context, evaluations []extension.ManualEvaluation, direct string) ([]registry.Component, error) {
	spec := importPickerSpec(current, evaluations)
	if direct != "" {
		spec.Direct = []string{direct}
	}
	result, err := present.Picker(ctx, pio, spec)
	if err != nil {
		return nil, err
	}
	var chosen []registry.Component
	for _, id := range result.Selected {
		for _, e := range evaluations {
			if e.Component.QualifiedName() == id {
				chosen = append(chosen, e.Component)
			}
		}
	}
	return chosen, nil
}

func importPickerSpec(current workcontext.Context, evaluations []extension.ManualEvaluation) present.PickerSpec {
	label := current.State.Work.Slug
	if label == "" {
		label = current.State.Work.Branch
	}
	scope := "Work · " + pluginadmin.SafeText(label)

	// Eligible importers lead; each group keeps the qualified-name order.
	ordered := slices.Clone(evaluations)
	slices.SortStableFunc(ordered, func(a, b extension.ManualEvaluation) int {
		switch {
		case a.Eligible() == b.Eligible():
			return 0
		case a.Eligible():
			return -1
		}
		return 1
	})

	names := map[string]int{}
	for _, e := range ordered {
		names[importerName(e.Component)]++
	}
	title := func(id string) string {
		for _, e := range ordered {
			if e.Component.QualifiedName() != id {
				continue
			}
			name := importerName(e.Component)
			if names[name] > 1 {
				name += " (" + pluginadmin.SafeText(id) + ")"
			}
			return name
		}
		return pluginadmin.SafeText(id)
	}

	items := make([]present.PickerItem, len(ordered))
	for i, e := range ordered {
		id := e.Component.QualifiedName()
		safeID := pluginadmin.SafeText(id)
		name := importerName(e.Component)
		description := pluginadmin.SafeText(e.Component.Manual.Description)
		item := present.PickerItem{ID: id, Title: name, Search: safeID, Preview: description}
		if item.Preview == "" {
			item.Preview = safeID
		}
		if names[name] > 1 {
			item.Detail = safeID
		}
		if !e.Eligible() {
			item.Unavailable, item.Status, item.Preview = true, "Unavailable", unavailableReason(e)
		}
		page := present.PickerPage{Title: name, Scope: scope}
		if description != "" {
			page.Blocks = append(page.Blocks, present.PickerBlock{Text: description})
		}
		page.Blocks = append(page.Blocks,
			present.PickerBlock{Properties: []present.CatalogProperty{{Label: "Importer", Value: safeID}}},
			present.PickerBlock{Text: "Requirements", Checks: requirementChecks(e)})
		item.Details = page
		items[i] = item
	}

	return present.PickerSpec{
		Title: "Import context", Scope: scope,
		Noun: "importers", NounOne: "importer", ExitLabel: "exit",
		SelectLabel: "Select importer", RemoveLabel: "Remove from selection",
		Items: items,
		Review: func(ids []string) (present.PickerReview, error) {
			list := make([]string, len(ids))
			for i, id := range ids {
				list[i] = "· " + title(id)
			}
			question := fmt.Sprintf("Run %d importers?", len(ids))
			if len(ids) == 1 {
				question = "Run 1 importer?"
			}
			return present.PickerReview{PickerPrompt: present.PickerPrompt{
				Page: present.PickerPage{Title: question, Scope: scope, Blocks: []present.PickerBlock{
					{Text: strings.Join(list, "\n")},
					{Text: "Importers may write files in this Work."},
				}},
				Accept: "Run import", Reject: "Cancel",
			}}, nil
		},
	}
}

func importerName(c registry.Component) string {
	return pluginadmin.SafeText(c.Manual.DisplayName)
}

// unavailableReason names the first unmet criterion; the details page lists
// them all.
func unavailableReason(e extension.ManualEvaluation) string {
	if !e.Enabled {
		return "Plugin disabled"
	}
	var missing []string
	for _, r := range e.Requirements {
		if !r.Met {
			missing = append(missing, pluginadmin.SafeText(r.Input))
		}
	}
	if len(missing) == 0 {
		return ""
	}
	reason := "Missing required input: " + missing[0]
	if len(missing) > 1 {
		reason += fmt.Sprintf(" (+%d more)", len(missing)-1)
	}
	return reason
}

func requirementChecks(e extension.ManualEvaluation) []present.PickerCheck {
	kinds := map[string]string{plugin.SourceWork: "Work fact", plugin.SourceLink: "Link", plugin.SourceMeta: "Metadata"}
	checks := []present.PickerCheck{{Label: "Plugin enabled", Met: e.Enabled, Unmet: "disabled"}}
	for _, r := range e.Requirements {
		check := present.PickerCheck{Label: "Input", Value: pluginadmin.SafeText(r.Input), Met: r.Met}
		if in, err := plugin.ParseInput(r.Input); err == nil {
			check.Label, check.Value = kinds[in.Source], pluginadmin.SafeText(in.Key)
		}
		checks = append(checks, check)
	}
	return checks
}
