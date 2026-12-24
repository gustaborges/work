// Package backlogstate is the persisted shape of per-repository backlog
// personalization (state/repository_backlogs.json). It holds no items. Writes
// go through the administrative journal (internal/adminstate).
package backlogstate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/gustaborges/work/internal/jsonx"
)

// Schema is the only supported document schema.
const Schema = 1

// Owner identifies a provider component for one source registration. Settings
// saved for an owner are never applied to another registration.
type Owner struct {
	Component      string `json:"component"`
	RegistrationID string `json:"registration_id"`
}

// ViewRef identifies one view of an owner. Custom view IDs carry the reserved
// "custom-" prefix.
type ViewRef struct {
	Owner
	View string `json:"view"`
}

// ProviderSettings is an owner's repository-level configuration.
type ProviderSettings struct {
	Owner
	Config json.RawMessage `json:"config"`
}

// Override replaces the supplied fields of a preset view.
type Override struct {
	ViewRef
	Title  string          `json:"title,omitempty"`
	Config json.RawMessage `json:"config,omitempty"`
}

// CustomView is a user-defined view.
type CustomView struct {
	ViewRef
	Title  string          `json:"title"`
	Config json.RawMessage `json:"config"`
}

// Record is one repository's personalization.
type Record struct {
	Providers []ProviderSettings `json:"providers,omitempty"`
	Overrides []Override         `json:"overrides,omitempty"`
	Hidden    []ViewRef          `json:"hidden,omitempty"`
	Custom    []CustomView       `json:"custom,omitempty"`
	Order     []ViewRef          `json:"order,omitempty"`
	Preferred *ViewRef           `json:"preferred,omitempty"`
	LastUsed  *ViewRef           `json:"last_used,omitempty"`
}

// Store is the document, keyed by repository identity digest.
type Store struct {
	Schema       int               `json:"schema"`
	Repositories map[string]Record `json:"repositories"`
}

// New returns an empty document.
func New() *Store { return &Store{Schema: Schema, Repositories: map[string]Record{}} }

// Load reads path. A missing file is an empty document and nothing is created;
// any other shape than the current schema is an error.
func Load(path string) (*Store, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return New(), nil
	}
	if err != nil {
		return nil, err
	}
	var s Store
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil || jsonx.TrailingData(dec) || s.Schema != Schema {
		return nil, fmt.Errorf("backlogstate: %s is not a schema %d document", path, Schema)
	}
	if s.Repositories == nil {
		s.Repositories = map[string]Record{}
	}
	return &s, nil
}
