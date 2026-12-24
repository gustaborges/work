package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/gustaborges/work/internal/semconv"
)

// Item is one entry of a Reviewer's requires or optional list: either the name
// of an Importer in the same manifest, or a capability that any installed
// Importer may provide. Exactly one of Importer and Capability is set.
//
// In JSON a named Importer is a string and a capability is an object.
type Item struct {
	Importer   string
	Capability string
	// Into, when set on a capability, overrides where its files are placed.
	Into string
}

// itemKeys are the fields of capabilityItem.
var itemKeys = []string{"capability", "into"}

type capabilityItem struct {
	Capability string  `json:"capability"`
	Into       *string `json:"into,omitempty"`
}

// Name is what the item asks for: the Importer's name or the capability's key.
func (i Item) Name() string {
	if i.Importer != "" {
		return i.Importer
	}
	return i.Capability
}

// MarshalJSON renders the item in the spelling a manifest uses.
func (i Item) MarshalJSON() ([]byte, error) {
	if i.Importer != "" {
		return json.Marshal(i.Importer)
	}
	c := capabilityItem{Capability: i.Capability}
	if i.Into != "" {
		c.Into = &i.Into
	}
	return json.Marshal(c)
}

// UnmarshalJSON accepts a non-empty Importer name or a capability object. It
// refuses unknown fields, a capability that is not a public semantic key and a
// destination outside the Work.
func (i *Item) UnmarshalJSON(data []byte) error {
	*i = Item{}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte(`"`)) {
		if err := json.Unmarshal(data, &i.Importer); err != nil {
			return err
		}
		if strings.TrimSpace(i.Importer) == "" {
			return fmt.Errorf("an item naming an Importer must be non-empty")
		}
		return nil
	}
	var c capabilityItem
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return fmt.Errorf("an item is an Importer name or a capability object: %w", err)
	}
	if err := validateCapability(c.Capability); err != nil {
		return fmt.Errorf("capability: %w", err)
	}
	i.Capability = c.Capability
	if c.Into != nil {
		if err := validateInto(*c.Into); err != nil {
			return err
		}
		i.Into = *c.Into
	}
	return nil
}

func validateCapability(key string) error {
	if err := semconv.ValidKey(key); err != nil {
		return err
	}
	if semconv.IsPrivate(key) {
		return fmt.Errorf("%q is private; a capability is a public key", key)
	}
	return nil
}

// validateInto requires a clean, slash-separated folder relative to the Work
// that cannot reach the worktree or the snapshot.
func validateInto(into string) error {
	first, _, _ := strings.Cut(into, "/")
	if into == "." || !fs.ValidPath(into) || strings.ContainsAny(into, `\:`) ||
		strings.EqualFold(first, "worktree") || strings.EqualFold(first, "work-state.json") {
		return fmt.Errorf("into %q must be a folder relative to the Work, without %q, outside %q and the snapshot", into, "..", "worktree")
	}
	return nil
}

// validateProvision checks an Importer's provides, pattern and into.
func validateProvision(raw map[string]json.RawMessage, c Component) error {
	has := func(k string) bool { _, ok := raw[k]; return ok }
	if has("provides") {
		if err := validateCapability(c.Provides); err != nil {
			return fmt.Errorf("provides: %w", err)
		}
	}
	if has("into") {
		if err := validateInto(c.Into); err != nil {
			return err
		}
	}
	if !has("pattern") {
		return nil
	}
	if _, err := regexp.Compile(c.Pattern); err != nil {
		return fmt.Errorf("pattern %q is not a valid regular expression: %w", c.Pattern, err)
	}
	if !has("provides") {
		return fmt.Errorf("an importer's pattern requires provides")
	}
	links := 0
	for _, s := range c.Inputs {
		if in, err := ParseInput(s); err == nil && in.Source == SourceLink && !in.Optional {
			links++
		}
	}
	// With two required links it would be unclear which one the pattern matches.
	if links != 1 {
		return fmt.Errorf("an importer's pattern requires exactly one non-optional link input")
	}
	return nil
}

// validateManifestItems checks what only the whole manifest can tell: every
// item naming an Importer finds it, no item is listed twice, and every Importer
// can be run by something.
func validateManifestItems(components []Component) error {
	importers := map[string]bool{}
	for _, c := range components {
		if c.Role == RoleImporter {
			importers[c.Name] = true
		}
	}
	named := map[string]bool{}
	for i, c := range components {
		if c.Role != RoleReviewer {
			continue
		}
		var seen []Item
		for _, item := range slices.Concat(c.Requires, c.Optional) {
			if item.Importer != "" {
				if !importers[item.Importer] {
					return fmt.Errorf("components[%d]: %q is not an importer of this plugin", i, item.Importer)
				}
				named[item.Importer] = true
			}
			if slices.ContainsFunc(seen, func(o Item) bool {
				return o.Importer == item.Importer && o.Capability == item.Capability
			}) {
				return fmt.Errorf("components[%d]: %q is listed more than once", i, item.Name())
			}
			seen = append(seen, item)
		}
	}
	for i, c := range components {
		if c.Role == RoleImporter && c.On == nil && c.Manual == nil && c.Provides == "" && !named[c.Name] {
			return fmt.Errorf("components[%d]: an importer needs at least one of on, manual, provides, or a reviewer naming it", i)
		}
	}
	return nil
}
