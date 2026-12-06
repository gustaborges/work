// Package skillinstall manages filesystem-local agent skill copies independently
// of Work application state.
package skillinstall

import "os"

// MarkerName is the ownership marker file written at the root of every
// Work-installed skill copy.
const MarkerName = ".work-skill.json"

// Options always selects the complete bundled collection for one vendor.
type Options struct {
	Scope  string
	Vendor string
}

// Destination is one resolved skill target. Anchor is the canonicalized
// scope root; Path is the skill directory beneath it.
type Destination struct{ Vendor, Skill, Scope, Anchor, Path string }

// Marker is the JSON content of MarkerName.
type Marker struct {
	Schema    int    `json:"schema"`
	Skill     string `json:"skill"`
	Algorithm string `json:"digest_algorithm"`
	Digest    string `json:"digest"`
}

// Result is one status row; nil digests encode as JSON null when unknown.
type Result struct {
	Vendor   string  `json:"vendor"`
	Skill    string  `json:"skill"`
	Path     string  `json:"path"`
	State    string  `json:"state"`
	Embedded string  `json:"embedded_digest"`
	Recorded *string `json:"recorded_digest"`
	Actual   *string `json:"actual_digest"`
	Error    string  `json:"error,omitempty"`
}
type identity struct {
	Path string
	Info os.FileInfo
}

// Observation is a coherent Result plus the evidence used to detect later
// changes before writing.
type Observation struct {
	Identities  []identity
	Result      Result
	Fingerprint string
}

// Plan pairs a destination with the observation it was planned against.
type Plan struct {
	Destination Destination
	Before      Observation
	Force       bool
}

// Outcome is one installation receipt: Action (installed, updated, unchanged,
// failed, not-attempted), Commit (none, committed, cleanup-pending,
// recovery-required) and an optional diagnostic token in Error.
type Outcome struct {
	Destination           Destination
	Action, Commit, Error string
}

// Record is the sibling transaction record that lets an interrupted install
// be recovered or proven unsafe to recover.
type Record struct {
	Schema         int    `json:"schema"`
	Operation      string `json:"operation"`
	Skill          string `json:"skill"`
	Stage          string `json:"stage"`
	Backup         string `json:"backup"`
	Phase          string `json:"phase"`
	OldExists      bool   `json:"old_exists"`
	OldFingerprint string `json:"old_fingerprint"`
	NewFingerprint string `json:"new_fingerprint"`
	NewDigest      string `json:"new_digest"`
	NewMarker      string `json:"new_marker"`
}
