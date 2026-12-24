package work

import (
	"fmt"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"
)

// Status tones. A tone only chooses a color; Work attaches no meaning to the
// status words beside it.
const (
	ToneNeutral = "neutral"
	ToneInfo    = "info"
	ToneSuccess = "success"
	ToneWarning = "warning"
	ToneDanger  = "danger"
)

var tones = []string{ToneNeutral, ToneInfo, ToneSuccess, ToneWarning, ToneDanger}

// maxLinkText bounds a label or a status word, in characters.
const maxLinkText = 32

// LinkStatus is the state a Linker reported for a link.
type LinkStatus struct {
	Text string `json:"text"`
	Tone string `json:"tone"`
	// Final means background refresh no longer checks the link.
	Final bool `json:"final,omitempty"`
}

// LinkDetails is what Work knows about one link key besides its value. A key
// may have details without a link: a check that found nothing is recorded too.
type LinkDetails struct {
	Label  string      `json:"label,omitempty"`
	Status *LinkStatus `json:"status,omitempty"`
	// CheckedAt is when a Linker last answered for the key (RFC 3339 UTC).
	CheckedAt string `json:"checked_at,omitempty"`
	// Pinned marks a value the user set with `work link`; refresh never
	// replaces it. It lives in the snapshot because index provenance is lost
	// on a rebuild.
	Pinned bool `json:"pinned,omitempty"`
}

// CheckedTime reports when the key was last checked.
func (d LinkDetails) CheckedTime() (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, d.CheckedAt)
	return t, err == nil
}

// ValidLinkText reports why s cannot be a link label or status word. Both
// reach the terminal, so control characters and line separators are refused.
func ValidLinkText(s string) error {
	if n := utf8.RuneCountInString(s); n < 1 || n > maxLinkText {
		return fmt.Errorf("must hold 1 to %d characters", maxLinkText)
	}
	for _, r := range s {
		if unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp) {
			return fmt.Errorf("must not hold control characters")
		}
	}
	return nil
}

// Validate reports why s is not a status Work can store and display.
func (s LinkStatus) Validate() error {
	if err := ValidLinkText(s.Text); err != nil {
		return fmt.Errorf("status text %w", err)
	}
	if !slices.Contains(tones, s.Tone) {
		return fmt.Errorf("status tone is not one of %v", tones)
	}
	return nil
}

func (d LinkDetails) validate() error {
	if d.Label != "" {
		if err := ValidLinkText(d.Label); err != nil {
			return fmt.Errorf("label %w", err)
		}
	}
	if d.Status != nil {
		if err := d.Status.Validate(); err != nil {
			return err
		}
	}
	if d.CheckedAt != "" {
		if _, ok := d.CheckedTime(); !ok {
			return fmt.Errorf("checked_at is not RFC 3339")
		}
	}
	return nil
}

// SetLink stores value under the stored key and discards everything recorded
// about the previous value. pinned marks a value the user chose.
func (s *State) SetLink(key, value string, pinned bool) {
	if s.Links == nil {
		s.Links = map[string]string{}
	}
	s.Links[key] = value
	delete(s.LinkDetails, key)
	if pinned {
		s.setDetails(key, LinkDetails{Pinned: true})
	}
}

// RecordCheck replaces what is known about key with the outcome of a check made
// at now. An empty label and a nil status record that nothing was found. The
// user's pin survives.
func (s *State) RecordCheck(key, label string, status *LinkStatus, now time.Time) {
	d := LinkDetails{Label: label, CheckedAt: now.UTC().Format(time.RFC3339), Pinned: s.LinkDetails[key].Pinned}
	if status != nil {
		copied := *status
		d.Status = &copied
	}
	s.setDetails(key, d)
}

func (s *State) setDetails(key string, d LinkDetails) {
	if s.LinkDetails == nil {
		s.LinkDetails = map[string]LinkDetails{}
	}
	s.LinkDetails[key] = d
}
