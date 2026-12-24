package backlog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
)

const (
	maxSchemaDepth = 16
	maxConfigBytes = 64 << 10
)

// Schema is the supported subset of JSON Schema a provider may declare for its
// configuration: closed objects, scalars, arrays, enum and default. Any other
// keyword is rejected.
type Schema struct {
	Type                 string             `json:"type"`
	Properties           map[string]*Schema `json:"properties,omitempty"`
	Required             []string           `json:"required,omitempty"`
	AdditionalProperties *bool              `json:"additionalProperties,omitempty"`
	Items                *Schema            `json:"items,omitempty"`
	Enum                 []any              `json:"enum,omitempty"`
	Default              any                `json:"default,omitempty"`
}

// emptySchema is what a provider that declares none accepts: only {}.
func emptySchema() *Schema {
	closed := false
	return &Schema{Type: "object", AdditionalProperties: &closed}
}

// ParseSchema validates a declared schema. An absent schema accepts only an
// empty object.
func ParseSchema(raw json.RawMessage) (*Schema, error) {
	if len(raw) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return emptySchema(), nil
	}
	if err := checkDocument(raw); err != nil {
		return nil, err
	}
	var s Schema
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("unsupported schema: %w", err)
	}
	if s.Type != "object" {
		return nil, errors.New("the root schema must be an object")
	}
	if err := s.check(1); err != nil {
		return nil, err
	}
	return &s, nil
}

func (s *Schema) check(depth int) error {
	if s == nil || depth > maxSchemaDepth {
		return errors.New("schema is empty or nested too deeply")
	}
	switch s.Type {
	case "object":
		if s.AdditionalProperties == nil || *s.AdditionalProperties {
			return errors.New("object schemas require additionalProperties false")
		}
		for _, p := range s.Properties {
			if err := p.check(depth + 1); err != nil {
				return err
			}
		}
		for _, name := range s.Required {
			if _, ok := s.Properties[name]; !ok {
				return fmt.Errorf("required property %q is not declared", name)
			}
		}
	case "array":
		if err := s.Items.check(depth + 1); err != nil {
			return err
		}
	case "string", "boolean", "integer", "number":
	default:
		return fmt.Errorf("unsupported type %q", s.Type)
	}
	if s.Default != nil {
		if err := s.validate(s.Default, ""); err != nil {
			return fmt.Errorf("default does not match its schema: %w", err)
		}
	}
	return nil
}

func (s *Schema) validate(v any, path string) error {
	fail := func(want string) error {
		if path == "" {
			return fmt.Errorf("the value must be %s", want)
		}
		return fmt.Errorf("%q must be %s", path, want)
	}
	switch s.Type {
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return fail("an object")
		}
		for _, name := range s.Required {
			if _, ok := m[name]; !ok {
				return fmt.Errorf("property %q is required", name)
			}
		}
		for name, value := range m {
			p, ok := s.Properties[name]
			if !ok {
				return fmt.Errorf("property %q is not supported", name)
			}
			if err := p.validate(value, name); err != nil {
				return err
			}
		}
	case "array":
		a, ok := v.([]any)
		if !ok {
			return fail("an array")
		}
		for _, e := range a {
			if err := s.Items.validate(e, path); err != nil {
				return err
			}
		}
	case "string":
		if _, ok := v.(string); !ok {
			return fail("a string")
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fail("a boolean")
		}
	case "integer":
		if n, ok := v.(float64); !ok || n != math.Trunc(n) {
			return fail("an integer")
		}
	case "number":
		if _, ok := v.(float64); !ok {
			return fail("a number")
		}
	}
	if len(s.Enum) > 0 && !slices.ContainsFunc(s.Enum, func(e any) bool { return reflect.DeepEqual(e, v) }) {
		return fail("one of the declared values")
	}
	return nil
}

func (s *Schema) defaults() any {
	if s.Default != nil {
		return s.Default
	}
	if s.Type != "object" {
		return nil
	}
	out := map[string]any{}
	for name, p := range s.Properties {
		if d := p.defaults(); d != nil {
			out[name] = d
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Apply starts from the schema defaults, replaces top-level properties with
// each layer in turn and validates the result. Empty layers are skipped.
func (s *Schema) Apply(layers ...json.RawMessage) (json.RawMessage, error) {
	merged := map[string]any{}
	if d, ok := s.defaults().(map[string]any); ok {
		for k, v := range d {
			merged[k] = v
		}
	}
	for _, raw := range layers {
		if len(raw) == 0 {
			continue
		}
		if len(raw) > maxConfigBytes {
			return nil, fmt.Errorf("configuration exceeds %d bytes", maxConfigBytes)
		}
		if err := checkDocument(raw); err != nil {
			return nil, err
		}
		var layer map[string]any
		if err := json.Unmarshal(raw, &layer); err != nil || layer == nil {
			return nil, errors.New("configuration must be a JSON object")
		}
		for k, v := range layer {
			merged[k] = v
		}
	}
	if err := s.validate(merged, ""); err != nil {
		return nil, err
	}
	return json.Marshal(merged)
}

// checkDocument rejects malformed or trailing JSON, duplicate object keys and
// excessive nesting, all of which encoding/json accepts silently.
func checkDocument(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var walk func(depth int) error
	walk = func(depth int) error {
		tok, err := dec.Token()
		if err != nil {
			return errors.New("malformed JSON")
		}
		delim, ok := tok.(json.Delim)
		if !ok {
			return nil
		}
		// Schema nesting alternates two JSON levels per schema level.
		if depth > 2*maxSchemaDepth {
			return errors.New("JSON is nested too deeply")
		}
		seen := map[string]bool{}
		for dec.More() {
			if delim == '{' {
				key, err := dec.Token()
				name, _ := key.(string)
				if err != nil || seen[name] {
					return fmt.Errorf("duplicate or malformed key %q", name)
				}
				seen[name] = true
			}
			if err := walk(depth + 1); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	}
	if err := walk(1); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data after JSON value")
	}
	return nil
}
