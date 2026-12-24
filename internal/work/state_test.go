package work

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// schemaExample mirrors the example in contracts/work-state.schema.json.
const schemaExample = `{
  "schema": 1,
  "work": {
    "id": "01JB0K3M7Q8ZC4X2N6R9WFD5AE",
    "slug": "add-retry-logic",
    "status": "in-progress",
    "start_mode": "new",
    "starter": "local-path-starter",
    "branch": "add-retry-logic",
    "base_branch": "main",
    "branch_convention": "freeform",
    "created_at": "2026-09-05T14:03:11Z",
    "last_accessed_at": "2026-09-05T14:03:11Z"
  },
  "meta": {},
  "links": {}
}`

func TestDecodeAndValidateExample(t *testing.T) {
	s, err := Decode([]byte(schemaExample))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if err := s.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if s.Work.Slug != "add-retry-logic" || s.Work.BranchConvention != "freeform" {
		t.Errorf("decoded wrong: %+v", s.Work)
	}
}

func TestDecodeRejectsUnknownField(t *testing.T) {
	bad := strings.Replace(schemaExample, `"meta": {}`, `"meta": {}, "extra": 1`, 1)
	if _, err := Decode([]byte(bad)); err == nil {
		t.Fatal("Decode: want error on unknown top-level field")
	}
	badWork := strings.Replace(schemaExample, `"slug": "add-retry-logic",`, `"slug": "x", "repo_path": "/p",`, 1)
	if _, err := Decode([]byte(badWork)); err == nil {
		t.Fatal("Decode: want error on unknown work.* field")
	}
}

func TestValidateRejects(t *testing.T) {
	base := func() *State {
		s, _ := Decode([]byte(schemaExample))
		return s
	}

	cases := map[string]func(*State){
		"missing id":                                func(s *State) { s.Work.ID = "" },
		"missing slug":                              func(s *State) { s.Work.Slug = "" },
		"missing starter":                           func(s *State) { s.Work.Starter = "" },
		"missing branch":                            func(s *State) { s.Work.Branch = "" },
		"missing base_branch":                       func(s *State) { s.Work.BaseBranch = "" },
		"missing convention":                        func(s *State) { s.Work.BranchConvention = "" },
		"missing created_at":                        func(s *State) { s.Work.CreatedAt = "" },
		"unknown status":                            func(s *State) { s.Work.Status = "paused" },
		"archived on schema 1":                      func(s *State) { s.Work.Status = "archived" },
		"contribution with slug/convention present": func(s *State) { s.Work.StartMode = "contribution" },
		"unknown start_mode":                        func(s *State) { s.Work.StartMode = "rebase" },
		"bad timestamp":                             func(s *State) { s.Work.CreatedAt = "yesterday" },
		"unsupported schema":                        func(s *State) { s.Schema = 7 },
		"archived without archived_at":              func(s *State) { s.Schema = 2; s.Work.Status = "archived" },
		"archived_at without archived status":       func(s *State) { s.Schema = 2; s.Work.ArchivedAt = "2026-09-06T18:22:00Z" },
	}
	for name, mutate := range cases {
		s := base()
		mutate(s)
		if err := s.Validate(); err == nil {
			t.Errorf("%s: Validate returned nil, want error", name)
		}
	}
}

func TestWriteReadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work-state.json")
	in, _ := Decode([]byte(schemaExample))
	if err := Write(path, in); err != nil {
		t.Fatalf("Write: %v", err)
	}
	out, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	// An older document is upgraded to the current schema on the first write.
	if out.Work != in.Work || out.Schema != 6 {
		t.Errorf("round trip mismatch: %+v vs %+v (schema %d)", out.Work, in.Work, out.Schema)
	}

	// On-disk form is valid JSON with the closed shape.
	raw, _ := os.ReadFile(path)
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatalf("on-disk not JSON: %v", err)
	}
	for _, k := range []string{"schema", "work", "meta", "links"} {
		if _, ok := generic[k]; !ok {
			t.Errorf("on-disk missing %q", k)
		}
	}
}

func TestDecodeSchemaRules(t *testing.T) {
	// schema 1 carrying archived_at is corrupt.
	bad := strings.Replace(schemaExample,
		`"last_accessed_at": "2026-09-05T14:03:11Z"`,
		`"last_accessed_at": "2026-09-05T14:03:11Z", "archived_at": "2026-09-06T00:00:00Z"`, 1)
	if _, err := Decode([]byte(bad)); err == nil {
		t.Error("Decode: want error on schema-1 document with archived_at")
	}

	// schema 1 that is archived is corrupt.
	badStatus := strings.Replace(schemaExample, `"status": "in-progress"`, `"status": "archived"`, 1)
	if _, err := Decode([]byte(badStatus)); err == nil {
		t.Error("Decode: want error on schema-1 archived document")
	}

	// Unsupported schema version.
	future := strings.Replace(schemaExample, `"schema": 1`, `"schema": 7`, 1)
	if _, err := Decode([]byte(future)); err == nil {
		t.Error("Decode: want error on schema 7")
	}
}

func TestDecodeAcceptsSchema3ContributionMode(t *testing.T) {
	const contributionExample = `{
  "schema": 3,
  "work": {
    "id": "01JB0K9X5N8ZC4X2N6R9WFD5AG",
    "status": "in-progress",
    "start_mode": "contribution",
    "starter": "github-plugin/github-pull-request-starter",
    "branch": "feature/source-branch",
    "base_branch": "feature/source-branch",
    "created_at": "2026-09-12T15:05:00Z",
    "last_accessed_at": "2026-09-12T15:05:00Z"
  },
  "meta": {},
  "links": {}
}`
	s, err := Decode([]byte(contributionExample))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if err := s.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if s.Work.Slug != "" || s.Work.BranchConvention != "" {
		t.Errorf("contribution mode: slug/branch_convention should be absent, got %+v", s.Work)
	}

	// The inverse: contribution mode with slug present is rejected.
	bad := strings.Replace(contributionExample, `"status": "in-progress",`, `"status": "in-progress", "slug": "x",`, 1)
	s2, err := Decode([]byte(bad))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if err := s2.Validate(); err == nil {
		t.Error("Validate: want error on contribution mode with slug present")
	}

	// fork mode requires slug/branch_convention like new mode.
	fork := strings.Replace(contributionExample, `"start_mode": "contribution",`, `"start_mode": "fork",`, 1)
	s3, err := Decode([]byte(fork))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if err := s3.Validate(); err == nil {
		t.Error("Validate: want error on fork mode with slug/branch_convention absent")
	}
}

func TestArchivedRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work-state.json")
	s, _ := Decode([]byte(schemaExample))
	now := time.Date(2026, 9, 6, 18, 22, 0, 0, time.UTC)
	s.Archive(now)
	if err := Write(path, s); err != nil {
		t.Fatalf("Write(archived): %v", err)
	}
	out, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if out.Schema != 6 || out.Work.Status != StatusArchived {
		t.Fatalf("archived snapshot: schema %d status %q", out.Schema, out.Work.Status)
	}
	if out.Work.ArchivedAt != "2026-09-06T18:22:00Z" || out.Work.LastAccessedAt != "2026-09-06T18:22:00Z" {
		t.Errorf("archived timestamps: archived_at %q last_accessed_at %q", out.Work.ArchivedAt, out.Work.LastAccessedAt)
	}

	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"archived_at"`) {
		t.Errorf("on-disk form missing archived_at:\n%s", raw)
	}
}

func TestTouchBumpsLastAccessed(t *testing.T) {
	s, _ := Decode([]byte(schemaExample))
	now := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	s.Touch(now)
	if s.Work.LastAccessedAt != "2026-10-01T09:00:00Z" {
		t.Errorf("Touch: last_accessed_at = %q", s.Work.LastAccessedAt)
	}
	if s.Work.Status != StatusInProgress || s.Work.ArchivedAt != "" {
		t.Errorf("Touch changed more than last_accessed_at: %+v", s.Work)
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate after Touch: %v", err)
	}
}

func TestActiveSnapshotOmitsArchivedAt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work-state.json")
	s, _ := Decode([]byte(schemaExample))
	if err := Write(path, s); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "archived_at") {
		t.Errorf("active snapshot emits archived_at:\n%s", raw)
	}
}

func TestWriteRejectsInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work-state.json")
	in, _ := Decode([]byte(schemaExample))
	in.Work.Status = "archived"
	if err := Write(path, in); err == nil {
		t.Fatal("Write(invalid): want error")
	}
	if _, err := os.Stat(path); err == nil {
		t.Errorf("invalid state was written to disk")
	}
}

func TestImportsRoundTripAndOlderSchemas(t *testing.T) {
	for _, schema := range []string{"1", "2", "3", "4"} {
		old, err := Decode([]byte(strings.Replace(schemaExample, `"schema": 1`, `"schema": `+schema, 1)))
		if err != nil || old.Validate() != nil || old.Imports != nil {
			t.Fatalf("schema %s: %v %v", schema, err, old)
		}
	}
	path := filepath.Join(t.TempDir(), "work-state.json")
	in, _ := Decode([]byte(schemaExample))
	if err := Write(path, in); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), `"imports"`) {
		t.Fatalf("empty imports written:\n%s", raw)
	}
	in.Imports = map[string]ImportRecord{"review/comments.md": validImport()}
	if err := Write(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Read(path)
	if err != nil || !reflect.DeepEqual(out.Imports, in.Imports) {
		t.Fatal(out, err)
	}
}

func validImport() ImportRecord {
	return ImportRecord{Importer: "github@acme/pr-comments", RegistrationID: "0123456789abcdef0123456789abcdef", SHA256: strings.Repeat("a", 64)}
}

func TestImportsValidation(t *testing.T) {
	check := func(name, rel string, change func(*State, *ImportRecord)) {
		t.Run(name, func(t *testing.T) {
			s, _ := Decode([]byte(schemaExample))
			s.Schema = Schema
			r := validImport()
			if change != nil {
				change(s, &r)
			}
			s.Imports = map[string]ImportRecord{rel: r}
			if err := s.Validate(); err == nil {
				t.Errorf("accepted %q %+v", rel, r)
			}
		})
	}
	for _, rel := range []string{"", ".", "..", "../x", "a/../../x", "/abs", "a//b", "./a", "a/"} {
		check("path "+rel, rel, nil)
	}
	check("importer", "a", func(_ *State, r *ImportRecord) { r.Importer = "pr-comments" })
	check("registration", "a", func(_ *State, r *ImportRecord) { r.RegistrationID = "nope" })
	check("short hash", "a", func(_ *State, r *ImportRecord) { r.SHA256 = "abc" })
	check("uppercase hash", "a", func(_ *State, r *ImportRecord) { r.SHA256 = strings.Repeat("A", 64) })
	check("old schema", "a", func(s *State, _ *ImportRecord) { s.Schema = 4 })
}

func reviewState() *State {
	s := &State{
		Schema: Schema,
		Work: WorkSection{
			ID: "01JB0K3M7Q8ZC4X2N6R9WFD5AE", Status: StatusInProgress, StartMode: StartModeReview,
			Starter: "github-pr-starter", Branch: "feature/x", BaseBranch: "main",
			BaseCommit: strings.Repeat("a", 40), HeadCommit: strings.Repeat("b", 40),
			CreatedAt: "2026-12-24T10:00:00Z", LastAccessedAt: "2026-12-24T10:00:00Z",
		},
		Meta:  map[string]any{},
		Links: map[string]string{},
	}
	s.SetLink(ReviewLinkKey, "https://github.com/owner/repo/pull/1", true)
	return s
}

func TestReviewRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work-state.json")
	want := reviewState()
	if err := Write(path, want); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip changed the document:\n got %+v\nwant %+v", got, want)
	}
	if got.Work.Area() != AreaReviews {
		t.Errorf("Area = %q, want %q", got.Work.Area(), AreaReviews)
	}
}

func TestAreaFollowsStatusOutsideReviews(t *testing.T) {
	for status, area := range map[string]string{StatusInProgress: AreaInProgress, StatusArchived: AreaArchived} {
		w := WorkSection{Status: status, StartMode: StartModeNew}
		if w.Area() != area {
			t.Errorf("Area for %s = %q, want %q", status, w.Area(), area)
		}
	}
}

func TestReviewValidationRules(t *testing.T) {
	cases := map[string]func(*State){
		"schema 5":          func(s *State) { s.Schema = 5 },
		"slug":              func(s *State) { s.Work.Slug = "x" },
		"convention":        func(s *State) { s.Work.BranchConvention = "freeform" },
		"archived":          func(s *State) { s.Work.Status = StatusArchived; s.Work.ArchivedAt = s.Work.CreatedAt },
		"no base commit":    func(s *State) { s.Work.BaseCommit = "" },
		"short head commit": func(s *State) { s.Work.HeadCommit = "abc1234" },
		"no link":           func(s *State) { delete(s.Links, ReviewLinkKey) },
		"unpinned link":     func(s *State) { delete(s.LinkDetails, ReviewLinkKey) },
		"head commit outside a review": func(s *State) {
			s.Work.StartMode, s.Work.Slug, s.Work.BranchConvention = StartModeNew, "x", "freeform"
		},
	}
	for name, mutate := range cases {
		s := reviewState()
		mutate(s)
		if err := s.Validate(); err == nil {
			t.Errorf("%s: Validate accepted the document", name)
		}
	}
}
