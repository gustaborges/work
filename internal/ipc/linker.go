package ipc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"unicode"

	"github.com/gustaborges/work/internal/work"
)

// MaxLinkerItems is the most items one Linker run is sent.
const MaxLinkerItems = 20

// LinkerItem is one Work and key a Linker is asked about. An empty Value asks
// for discovery. Otherwise the Linker describes Value, or, when MayReplace is
// set, may answer with a more recent link for the same Work.
type LinkerItem struct {
	// ID is opaque and unique within one run.
	ID         string `json:"id"`
	Value      string `json:"value,omitempty"`
	MayReplace bool   `json:"may_replace,omitempty"`
	// Inputs holds only the declared inputs that resolved, keyed by bare key.
	Inputs map[string]any `json:"inputs"`
}

// LinkerInput is the stdin payload for a Linker: 1 to MaxLinkerItems items.
type LinkerInput struct {
	Items []LinkerItem `json:"items"`
}

// LinkerResult is the answer for one item. Error is set instead of everything
// else when the Linker could not check that item.
type LinkerResult struct {
	ID     string           `json:"id"`
	Value  string           `json:"value,omitempty"`
	Label  string           `json:"label,omitempty"`
	Status *work.LinkStatus `json:"status,omitempty"`
	Error  string           `json:"error,omitempty"`
}

// LinkerResponse is a Linker's stdout payload.
type LinkerResponse struct {
	Items []LinkerResult `json:"items"`
}

// LinkerAnswers is a parsed response, keyed by item ID. An item in neither map
// was omitted, which means nothing was found.
type LinkerAnswers struct {
	// Results holds the accepted answers, reported errors included.
	Results map[string]LinkerResult
	// Invalid holds why an item's answer was rejected. Each error wraps
	// ErrInvalidResponse and never repeats what the component sent.
	Invalid map[string]error
}

// InvokeLinker runs a Linker over in. Empty stdout and {} answer nothing. An
// error means the whole run failed and no item was answered: a start failure or
// non-zero exit, or, wrapping ErrInvalidResponse, output that is not one JSON
// object, a non-empty object without "items", "items" that is not an array, an unknown or repeated id, or output
// over the size limit. A single bad item is reported in Invalid instead. The
// Result is returned in every case so the caller can report the exit status and
// stderr tail.
func InvokeLinker(ctx context.Context, t Target, in LinkerInput) (LinkerAnswers, Result, error) {
	for i := range in.Items {
		if in.Items[i].Inputs == nil {
			in.Items[i].Inputs = map[string]any{}
		}
	}
	stdin, err := json.Marshal(in)
	if err != nil {
		return LinkerAnswers{}, Result{}, err
	}
	res, err := RunContext(ctx, t, stdin)
	if err != nil {
		return LinkerAnswers{}, res, err
	}
	answers, err := parseLinkerResponse(res.Stdout, in.Items)
	if err != nil {
		return LinkerAnswers{}, res, fmt.Errorf("ipc: linker %s: %w", t, err)
	}
	return answers, res, nil
}

func parseLinkerResponse(stdout []byte, sent []LinkerItem) (LinkerAnswers, error) {
	out := LinkerAnswers{Results: map[string]LinkerResult{}, Invalid: map[string]error{}}
	obj, err := decodeSingleObject(stdout)
	if err != nil {
		return out, err
	}
	raw, present := obj["items"]
	if !present {
		// Most likely a Linker written for another protocol; reading it as
		// "nothing found" would hide that and record the link as checked.
		if len(obj) > 0 {
			return out, fmt.Errorf("%w: the object has no items", ErrInvalidResponse)
		}
		return out, nil
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || items == nil {
		return out, fmt.Errorf("%w: items is not an array of objects", ErrInvalidResponse)
	}
	byID := make(map[string]LinkerItem, len(sent))
	for _, item := range sent {
		byID[item.ID] = item
	}
	seen := map[string]bool{}
	for _, fields := range items {
		var id string
		if json.Unmarshal(fields["id"], &id) != nil {
			return out, fmt.Errorf("%w: an item has no id", ErrInvalidResponse)
		}
		item, ok := byID[id]
		if !ok || seen[id] {
			return out, fmt.Errorf("%w: an item has an unknown or repeated id", ErrInvalidResponse)
		}
		seen[id] = true
		result, err := parseLinkerItem(item, fields)
		if err != nil {
			out.Invalid[id] = fmt.Errorf("%w: %w", ErrInvalidResponse, err)
			continue
		}
		out.Results[id] = result
	}
	return out, nil
}

func parseLinkerItem(sent LinkerItem, fields map[string]json.RawMessage) (LinkerResult, error) {
	result := LinkerResult{ID: sent.ID}
	present := func(name string) (json.RawMessage, bool) {
		v, ok := fields[name]
		return v, ok && string(bytes.TrimSpace(v)) != "null"
	}
	if raw, ok := present("error"); ok {
		if json.Unmarshal(raw, &result.Error) != nil || result.Error == "" {
			return result, errors.New("error must be a non-empty string")
		}
		if len(fields) != 2 {
			return result, errors.New("an item error carries no other field")
		}
		return result, nil
	}
	if raw, ok := present("value"); ok {
		if json.Unmarshal(raw, &result.Value) != nil || !validLinkerValue(result.Value) {
			return result, errors.New("value must be a non-empty string without control characters")
		}
		if sent.Value != "" && result.Value != sent.Value && !sent.MayReplace {
			return result, errors.New("the value differs from the one sent, which may not be replaced")
		}
	}
	// A discovery answer is a find only with a value; a label or status on its
	// own describes nothing.
	if sent.Value == "" && result.Value == "" {
		return result, nil
	}
	if raw, ok := present("label"); ok {
		if json.Unmarshal(raw, &result.Label) != nil {
			return result, errors.New("label must be a string")
		}
		if err := work.ValidLinkText(result.Label); err != nil {
			return result, fmt.Errorf("label %w", err)
		}
	}
	if raw, ok := present("status"); ok {
		var status work.LinkStatus
		if json.Unmarshal(raw, &status) != nil {
			return result, errors.New("status must be an object with text, tone and an optional final flag")
		}
		if err := status.Validate(); err != nil {
			return result, err
		}
		result.Status = &status
	}
	return result, nil
}

// validLinkerValue keeps a plugin's link from carrying terminal control
// sequences into reports.
func validLinkerValue(v string) bool {
	if v == "" {
		return false
	}
	for _, r := range v {
		if unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	return true
}
