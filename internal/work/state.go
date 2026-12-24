// Package work models a Work and its canonical on-disk snapshot,
// work-state.json. The snapshot is the single source of truth for a Work
// (ADR-0013); the SQLite projection is derived from it. The core is the only
// writer, and every write goes through internal/atomicfile.
//
// Schema 2 (F2) is an additive superset of schema 1: work.status gains
// "archived", work.archived_at is new (present iff the Work is archived), and
// work.last_accessed_at is now mutable (bumped on resume, set to the archival
// time on archive).
//
// Schema 3 (F4) is an additive superset of schema 2: work.start_mode widens
// from {"new"} to {"new","contribution","fork"}, and work.slug and
// work.branch_convention both become required unless start_mode ==
// "contribution" — in which case both MUST be absent, since contribution mode
// never runs the slug or convention step (FR-020). This mirrors the
// archived_at-iff-archived conditional schema 2 already established.
//
// Schema 4 is an additive superset of schema 3: work.base_commit records the
// commit the Work's branch was created from, and link_details holds what Linkers
// reported about each link.
//
// Schema 5 is an additive superset of schema 4: imports records, per imported
// file, which Importer wrote it and the hash of what it wrote (ADR-0041).
//
// Schema 6 is an additive superset of schema 5: work.start_mode gains "review"
// and work.head_commit records the commit a review was fetched at (ADR-0042).
//
// Read accepts schema 1 through 6; Write always emits schema 6, so an older
// file is upgraded in place the first time it is rewritten.
package work

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"time"

	"github.com/gustaborges/work/internal/atomicfile"
	"github.com/gustaborges/work/internal/pluginid"
)

// Schema is the schema version Write always emits.
const Schema = 6

// schemaImports is the first schema that may carry imports.
const schemaImports = 5

// schemaReview is the first schema that may describe a review.
const schemaReview = 6

// schemaMin is the oldest schema version Read accepts.
const schemaMin = 1

// Status values.
const (
	StatusInProgress = "in-progress"
	StatusArchived   = "archived"
)

// Start mode values (F4). StartModeNew is unchanged from F1/F2 ("start_modes"
// absent from the Starter response). StartModeFork and StartModeContribution
// arrive with F4 — both require start_modes to have been present on the
// Starter response.
const (
	StartModeNew          = "new"
	StartModeFork         = "fork"
	StartModeContribution = "contribution"
	// StartModeReview marks a disposable review of someone else's pull request.
	StartModeReview = "review"
)

// Areas are the workspace directories that hold Works, one level above each
// Work directory.
const (
	AreaInProgress = StatusInProgress
	AreaReviews    = "reviews"
	AreaArchived   = StatusArchived
)

// Areas lists every area a Work can live in.
var Areas = []string{AreaInProgress, AreaReviews, AreaArchived}

// ReviewLinkKey is the link that identifies what a review is of. There is at
// most one review per value.
const ReviewLinkKey = "scm.pull_request"

var fullObjectName = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// State is a whole work-state.json document.
type State struct {
	Schema int               `json:"schema"`
	Work   WorkSection       `json:"work"`
	Meta   map[string]any    `json:"meta"`
	Links  map[string]string `json:"links"`
	// LinkDetails is keyed like Links. Absent when nothing was ever checked.
	LinkDetails map[string]LinkDetails `json:"link_details,omitempty"`
	// Imports is keyed by the file's slash-separated path relative to the Work
	// directory. Directories are never recorded.
	Imports map[string]ImportRecord `json:"imports,omitempty"`
}

// ImportRecord says which Importer last wrote a file and what it wrote, which
// is what allows that Importer, and no other, to replace it while unchanged.
type ImportRecord struct {
	// Importer is the qualified name plugin@marketplace/name.
	Importer string `json:"importer"`
	// RegistrationID is the source registration of the Importer's package, so a
	// re-added marketplace does not inherit ownership.
	RegistrationID string `json:"registration_id"`
	// SHA256 is the lowercase hex digest of the content written.
	SHA256 string `json:"sha256"`
}

func (r ImportRecord) validate(rel string) error {
	if rel == "." || path.Clean(rel) != rel || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return fmt.Errorf("the path must be clean and relative to the Work")
	}
	if _, err := pluginid.ParseRef(r.Importer); err != nil {
		return fmt.Errorf("importer: %w", err)
	}
	if err := pluginid.ValidateRegistrationID(r.RegistrationID); err != nil {
		return fmt.Errorf("registration_id: %w", err)
	}
	if err := pluginid.ValidateHexDigest(r.SHA256); err != nil {
		return fmt.Errorf("sha256: %w", err)
	}
	return nil
}

// WorkSection is the core-governed "work" object. Plugins never write here.
type WorkSection struct {
	ID         string `json:"id"`
	Slug       string `json:"slug,omitempty"`
	Status     string `json:"status"`
	ArchivedAt string `json:"archived_at,omitempty"`
	StartMode  string `json:"start_mode"`
	Starter    string `json:"starter"`
	Branch     string `json:"branch"`
	BaseBranch string `json:"base_branch"`
	// BranchConvention is required in "new"/"fork" mode; MUST be absent in
	// "contribution" mode (the convention step never runs, FR-020).
	BranchConvention string `json:"branch_convention,omitempty"`
	// BaseCommit is the full object ID the branch was created from. It never
	// changes, and Works created before schema 4 have none.
	BaseCommit string `json:"base_commit,omitempty"`
	// HeadCommit is the commit a review was fetched at; only reviews have one.
	// For a review, BaseCommit is where it diverged from BaseBranch.
	HeadCommit     string `json:"head_commit,omitempty"`
	CreatedAt      string `json:"created_at"`
	LastAccessedAt string `json:"last_accessed_at"`
}

// Area is the workspace directory the Work belongs in. A review stays
// "in-progress" but lives apart from the other active Works.
func (w WorkSection) Area() string {
	if w.StartMode == StartModeReview {
		return AreaReviews
	}
	return w.Status
}

// Read parses a work-state.json file. Unknown fields are rejected (the schema is
// closed).
func Read(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("work-state: reading %s: %w", path, err)
	}
	return Decode(data)
}

// Decode parses work-state.json bytes without touching the filesystem. It
// accepts schema 1 through 6 and rejects a structurally impossible document (an
// unsupported schema version, or a schema-1 document that is archived or
// carries archived_at).
func Decode(data []byte) (*State, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var s State
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("work-state: %w", err)
	}
	if s.Meta == nil {
		s.Meta = map[string]any{}
	}
	if s.Links == nil {
		s.Links = map[string]string{}
	}
	if s.Schema < schemaMin || s.Schema > Schema {
		return nil, fmt.Errorf("work-state: unsupported schema %d (accept %d..%d)", s.Schema, schemaMin, Schema)
	}
	if s.Schema == 1 {
		if s.Work.Status != StatusInProgress || s.Work.ArchivedAt != "" {
			return nil, fmt.Errorf("work-state: schema 1 document must be in-progress with no archived_at")
		}
	}
	return &s, nil
}

// Write validates s, forces schema 6, and writes it to path atomically.
func Write(path string, s *State) error {
	return WriteContext(context.Background(), path, s)
}

// WriteContext is Write with a final cancellation check before the atomic
// replacement. After replacement, the saved state is committed success.
func WriteContext(ctx context.Context, path string, s *State) error {
	if s.Meta == nil {
		s.Meta = map[string]any{}
	}
	if s.Links == nil {
		s.Links = map[string]string{}
	}
	s.Schema = Schema
	if err := s.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("work-state: marshaling: %w", err)
	}
	data = append(data, '\n')
	if err := atomicfile.WriteFileContext(ctx, path, data); err != nil {
		return fmt.Errorf("work-state: writing %s: %w", path, err)
	}
	return nil
}

// Touch sets last_accessed_at to now (RFC 3339 UTC). It is the mutation a
// successful `work resume` commits to the snapshot.
func (s *State) Touch(now time.Time) {
	s.Work.LastAccessedAt = now.UTC().Format(time.RFC3339)
}

// Archive flips the Work to archived: status becomes "archived", archived_at and
// last_accessed_at are both set to now (RFC 3339 UTC). It is the canonical
// commit point of `work archive`.
func (s *State) Archive(now time.Time) {
	ts := now.UTC().Format(time.RFC3339)
	s.Work.Status = StatusArchived
	s.Work.ArchivedAt = ts
	s.Work.LastAccessedAt = ts
}

// Validate enforces the schema constraints. It accepts schema 1 through 6; the
// schema-2 rules (archived_at present iff status == "archived") also hold for
// a schema-1 document, which is always in-progress with no archived_at. The
// schema-3 rule (slug and branch_convention present iff start_mode !=
// "contribution") applies uniformly to every accepted schema, since a
// schema-1/2 document's slug/branch_convention are always non-empty in
// practice (those schemas required them unconditionally) and so already
// satisfy the "new"/"fork" branch of the rule.
func (s *State) Validate() error {
	if s.Schema < schemaMin || s.Schema > Schema {
		return fmt.Errorf("work-state: schema = %d, want %d..%d", s.Schema, schemaMin, Schema)
	}
	w := s.Work
	required := map[string]string{
		"id":               w.ID,
		"status":           w.Status,
		"start_mode":       w.StartMode,
		"starter":          w.Starter,
		"branch":           w.Branch,
		"base_branch":      w.BaseBranch,
		"created_at":       w.CreatedAt,
		"last_accessed_at": w.LastAccessedAt,
	}
	for name, val := range required {
		if val == "" {
			return fmt.Errorf("work-state: work.%s is required", name)
		}
	}
	if w.Status != StatusInProgress && w.Status != StatusArchived {
		return fmt.Errorf("work-state: work.status = %q, want %q or %q", w.Status, StatusInProgress, StatusArchived)
	}
	if w.Status == StatusArchived {
		if s.Schema < 2 {
			return fmt.Errorf("work-state: an archived Work requires schema >= 2")
		}
		if w.ArchivedAt == "" {
			return fmt.Errorf("work-state: work.archived_at is required when status is %q", StatusArchived)
		}
	} else if w.ArchivedAt != "" {
		return fmt.Errorf("work-state: work.archived_at must be absent unless status is %q", StatusArchived)
	}
	switch w.StartMode {
	case StartModeNew, StartModeFork:
		if w.Slug == "" || w.BranchConvention == "" {
			return fmt.Errorf("work-state: work.slug and work.branch_convention are required when start_mode is %q", w.StartMode)
		}
	case StartModeContribution:
		if w.Slug != "" || w.BranchConvention != "" {
			return fmt.Errorf("work-state: work.slug and work.branch_convention must be absent when start_mode is %q", StartModeContribution)
		}
	case StartModeReview:
		if err := s.validateReview(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("work-state: work.start_mode = %q, want %q, %q, %q, or %q", w.StartMode, StartModeNew, StartModeContribution, StartModeFork, StartModeReview)
	}
	if w.StartMode != StartModeReview && w.HeadCommit != "" {
		return fmt.Errorf("work-state: work.head_commit is only recorded for a review")
	}
	stamps := map[string]string{"created_at": w.CreatedAt, "last_accessed_at": w.LastAccessedAt}
	if w.ArchivedAt != "" {
		stamps["archived_at"] = w.ArchivedAt
	}
	for name, val := range stamps {
		if _, err := time.Parse(time.RFC3339, val); err != nil {
			return fmt.Errorf("work-state: work.%s = %q is not RFC 3339: %w", name, val, err)
		}
	}
	if s.Meta == nil || s.Links == nil {
		return fmt.Errorf("work-state: meta and links are required objects")
	}
	for key, d := range s.LinkDetails {
		if err := d.validate(); err != nil {
			return fmt.Errorf("work-state: link_details[%q]: %w", key, err)
		}
	}
	if s.Imports != nil && s.Schema < schemaImports {
		return fmt.Errorf("work-state: imports requires schema >= %d", schemaImports)
	}
	for rel, r := range s.Imports {
		if err := r.validate(rel); err != nil {
			return fmt.Errorf("work-state: imports[%q]: %w", rel, err)
		}
	}
	return nil
}

func (s *State) validateReview() error {
	w := s.Work
	if s.Schema < schemaReview {
		return fmt.Errorf("work-state: a review requires schema >= %d", schemaReview)
	}
	if w.Slug != "" || w.BranchConvention != "" {
		return fmt.Errorf("work-state: work.slug and work.branch_convention must be absent for a review")
	}
	if w.Status != StatusInProgress {
		return fmt.Errorf("work-state: a review cannot be archived")
	}
	for name, val := range map[string]string{"base_commit": w.BaseCommit, "head_commit": w.HeadCommit} {
		if !fullObjectName.MatchString(val) {
			return fmt.Errorf("work-state: work.%s must be a full object name for a review", name)
		}
	}
	if s.Links[ReviewLinkKey] == "" || !s.LinkDetails[ReviewLinkKey].Pinned {
		return fmt.Errorf("work-state: a review requires a pinned %s link", ReviewLinkKey)
	}
	return nil
}
