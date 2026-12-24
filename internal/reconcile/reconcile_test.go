package reconcile

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/work"
)

// writeSnap materializes a Work directory with a valid snapshot under
// <ws>/<area>/<dirName>/work-state.json and returns the snapshot path.
func writeSnap(t *testing.T, ws, area, dirName, id, slug, branch, status, last string) string {
	t.Helper()
	dir := filepath.Join(ws, area, dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &work.State{
		Schema: work.Schema,
		Work: work.WorkSection{
			ID: id, Slug: slug, Status: status, StartMode: "new",
			Starter: "local-path-starter", Branch: branch, BaseBranch: "main",
			BranchConvention: "freeform", CreatedAt: "2026-01-01T00:00:00Z",
			LastAccessedAt: last,
		},
		Meta:  map[string]any{},
		Links: map[string]string{},
	}
	if status == work.StatusArchived {
		s.Work.ArchivedAt = last
	}
	snap := filepath.Join(dir, "work-state.json")
	if err := work.Write(snap, s); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}
	return snap
}

type fingerprint struct {
	mtime time.Time
	sum   [32]byte
}

func fingerprintTree(t *testing.T, ws string) map[string]fingerprint {
	t.Helper()
	out := map[string]fingerprint{}
	err := filepath.Walk(ws, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if fi.IsDir() || filepath.Base(p) != "work-state.json" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[p] = fingerprint{mtime: fi.ModTime(), sum: sha256.Sum256(data)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertSnapshotsUntouched(t *testing.T, ws string, before map[string]fingerprint) {
	t.Helper()
	after := fingerprintTree(t, ws)
	if len(after) != len(before) {
		t.Fatalf("snapshot count changed: %d -> %d", len(before), len(after))
	}
	for p, b := range before {
		a, ok := after[p]
		if !ok {
			t.Errorf("snapshot vanished: %s", p)
			continue
		}
		if a.sum != b.sum {
			t.Errorf("snapshot content changed: %s", p)
		}
		if !a.mtime.Equal(b.mtime) {
			t.Errorf("snapshot mtime changed: %s (%v -> %v)", p, b.mtime, a.mtime)
		}
	}
}

func openDBAt(t *testing.T, path string) *projection.DB {
	t.Helper()
	db, err := projection.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestRebuildClassifiesAndOrders(t *testing.T) {
	ws := t.TempDir()
	writeSnap(t, ws, "in-progress", "demo_alpha", "01ALPHA0000000000000000000", "alpha", "alpha", "in-progress", "2026-06-01T00:00:00Z")
	writeSnap(t, ws, "in-progress", "demo_bravo", "01BRAVO0000000000000000000", "bravo", "bravo", "in-progress", "2026-06-03T00:00:00Z")
	writeSnap(t, ws, "archived", "20260605-demo_charlie", "01CHARLIE00000000000000000", "charlie", "charlie", "archived", "2026-06-05T00:00:00Z")
	// One corrupt snapshot: readable file, invalid JSON.
	badDir := filepath.Join(ws, "in-progress", "demo_delta")
	os.MkdirAll(badDir, 0o755)
	os.WriteFile(filepath.Join(badDir, "work-state.json"), []byte("not json"), 0o644)

	dbPath := filepath.Join(t.TempDir(), "work.db")
	before := fingerprintTree(t, ws)

	rep, err := Rebuild(ws, dbPath)
	if err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if rep.Indexed != 3 {
		t.Errorf("indexed = %d, want 3", rep.Indexed)
	}
	if len(rep.Skipped) != 1 || filepath.Base(filepath.Dir(rep.Skipped[0].Path)) != "demo_delta" {
		t.Errorf("skipped = %+v, want the demo_delta snapshot", rep.Skipped)
	}
	if rep.SnapshotsWritten != 0 {
		t.Errorf("SnapshotsWritten = %d, want 0", rep.SnapshotsWritten)
	}
	assertSnapshotsUntouched(t, ws, before)

	db := openDBAt(t, dbPath)
	if v, _ := db.UserVersion(); v != projection.SchemaVersion {
		t.Errorf("user_version = %d, want %d", v, projection.SchemaVersion)
	}
	all, _ := db.List()
	gotOrder := []string{all[0].Slug, all[1].Slug, all[2].Slug}
	want := []string{"charlie", "bravo", "alpha"}
	for i := range want {
		if gotOrder[i] != want[i] {
			t.Fatalf("order = %v, want %v", gotOrder, want)
		}
	}

	active, _ := db.ListActive()
	if len(active) != 2 {
		t.Errorf("active = %d, want 2", len(active))
	}
	var charlie projection.Work
	for _, w := range all {
		if w.Slug == "charlie" {
			charlie = w
		}
	}
	if charlie.Status != "archived" || charlie.WorktreePath != "" || charlie.RepoName != "demo" {
		t.Errorf("archived row wrong: %+v", charlie)
	}
	if charlie.ArchivedAt != "2026-06-05T00:00:00Z" {
		t.Errorf("archived_at = %q", charlie.ArchivedAt)
	}
	if filepath.Base(filepath.Dir(charlie.DirPath)) != "archived" {
		t.Errorf("archived dir_path = %q", charlie.DirPath)
	}
}

// writeRawSnap materializes a Work directory whose work-state.json holds exactly
// raw, for the skip-reason cases that a valid-State helper cannot express.
func writeRawSnap(t *testing.T, ws, area, dirName string, raw []byte) string {
	t.Helper()
	dir := filepath.Join(ws, area, dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	snap := filepath.Join(dir, "work-state.json")
	if err := os.WriteFile(snap, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return snap
}

// TestRebuildSkipsEverySkipReason exercises the non-fatal skip classes (FR-024):
// a file that is not JSON, a schema outside the accepted range, and a document
// that decodes but fails State.Validate. Every other snapshot still indexes
// and the rebuild does not error.
func TestRebuildSkipsEverySkipReason(t *testing.T) {
	ws := t.TempDir()
	writeSnap(t, ws, "in-progress", "demo_good", "01GOOD00000000000000000000", "good", "good", "in-progress", "2026-06-01T00:00:00Z")
	writeRawSnap(t, ws, "in-progress", "demo_notjson", []byte("{ not json"))
	writeRawSnap(t, ws, "in-progress", "demo_schema9", []byte(`{"schema":9,"work":{},"meta":{},"links":{}}`))
	// Decodes (schema 2, unknown fields disallowed but none present) yet fails
	// Validate: archived status with no archived_at.
	writeRawSnap(t, ws, "in-progress", "demo_invalid", []byte(`{"schema":2,"work":{`+
		`"id":"01INVALID0000000000000000","slug":"invalid","status":"archived","start_mode":"new",`+
		`"starter":"local-path-starter","branch":"invalid","base_branch":"main","branch_convention":"freeform",`+
		`"created_at":"2026-01-01T00:00:00Z","last_accessed_at":"2026-01-01T00:00:00Z"},"meta":{},"links":{}}`))

	dbPath := filepath.Join(t.TempDir(), "work.db")
	rep, err := Rebuild(ws, dbPath)
	if err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if rep.Indexed != 1 {
		t.Errorf("indexed = %d, want 1 (only demo_good)", rep.Indexed)
	}
	gotReasons := map[string]string{}
	for _, s := range rep.Skipped {
		gotReasons[filepath.Base(filepath.Dir(s.Path))] = s.Reason
	}
	for _, name := range []string{"demo_notjson", "demo_schema9", "demo_invalid"} {
		if gotReasons[name] == "" {
			t.Errorf("%s was not reported skipped; skipped = %+v", name, rep.Skipped)
		}
	}
}

// TestReconcileKeepsRowWhenSnapshotBecomesUnreadable: a snapshot that exists but
// can no longer be parsed must not cause its row to be dropped or overwritten —
// Reconcile never deletes on a read error and never invents a row (FR-024).
func TestReconcileKeepsRowWhenSnapshotBecomesUnreadable(t *testing.T) {
	ws := t.TempDir()
	snap := writeSnap(t, ws, "in-progress", "demo_alpha", "01ALPHA0000000000000000000", "alpha", "alpha", "in-progress", "2026-06-01T00:00:00Z")
	dbPath := filepath.Join(t.TempDir(), "work.db")
	if _, err := Rebuild(ws, dbPath); err != nil {
		t.Fatal(err)
	}
	db := openDBAt(t, dbPath)
	rowBefore, ok, err := db.Get("01ALPHA0000000000000000000")
	if err != nil {
		t.Fatalf("Get before reconcile: %v", err)
	}
	if !ok {
		t.Fatal("row for demo_alpha missing after rebuild")
	}

	// The file stays on disk but turns to garbage.
	if err := os.WriteFile(snap, []byte("corrupted"), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := Reconcile(db, ws)
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if rep.Dropped != 0 {
		t.Errorf("dropped = %d, want 0 (a read error must not drop the row)", rep.Dropped)
	}
	if len(rep.Skipped) != 1 {
		t.Errorf("skipped = %+v, want the one corrupt snapshot", rep.Skipped)
	}
	rowAfter, ok, err := db.Get("01ALPHA0000000000000000000")
	if err != nil {
		t.Fatalf("Get after reconcile: %v", err)
	}
	if !ok {
		t.Fatal("row dropped after its snapshot became unreadable")
	}
	if rowAfter != rowBefore {
		t.Errorf("row mutated from an unreadable snapshot:\n before %+v\n after  %+v", rowBefore, rowAfter)
	}
}

func TestReconcileFixesStaleAndDropsGhosts(t *testing.T) {
	ws := t.TempDir()
	writeSnap(t, ws, "in-progress", "demo_alpha", "01ALPHA0000000000000000000", "alpha", "alpha", "in-progress", "2026-06-01T00:00:00Z")
	dbPath := filepath.Join(t.TempDir(), "work.db")

	// Prime the DB with a rebuild, then hand-corrupt it.
	if _, err := Rebuild(ws, dbPath); err != nil {
		t.Fatal(err)
	}
	before := fingerprintTree(t, ws)

	db := openDBAt(t, dbPath)
	// Stale last_accessed_at on the real row.
	if err := db.SetAccessed("01ALPHA0000000000000000000", "2000-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	// A ghost row whose snapshot does not exist.
	ghost := projection.Work{
		ID: "01GHOST0000000000000000000", Slug: "ghost", Status: "in-progress", StartMode: "new",
		Starter: "local-path-starter", Branch: "ghost", BaseBranch: "main", BranchConvention: "freeform",
		RepoName: "demo", DirPath: filepath.Join(ws, "in-progress", "demo_ghost"),
		WorktreePath: filepath.Join(ws, "in-progress", "demo_ghost", "worktree"),
		SnapshotPath: filepath.Join(ws, "in-progress", "demo_ghost", "work-state.json"),
		CreatedAt:    "2026-01-01T00:00:00Z", LastAccessedAt: "2026-07-01T00:00:00Z",
	}
	if err := db.Upsert(ghost); err != nil {
		t.Fatal(err)
	}

	rep, err := Reconcile(db, ws)
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if rep.Dropped != 1 {
		t.Errorf("dropped = %d, want 1", rep.Dropped)
	}
	if rep.SnapshotsWritten != 0 {
		t.Errorf("SnapshotsWritten = %d, want 0", rep.SnapshotsWritten)
	}

	got, ok, _ := db.Get("01ALPHA0000000000000000000")
	if !ok || got.LastAccessedAt != "2026-06-01T00:00:00Z" {
		t.Errorf("stale time not corrected: %+v", got)
	}
	if _, ok, _ := db.Get("01GHOST0000000000000000000"); ok {
		t.Errorf("ghost row not dropped")
	}
	assertSnapshotsUntouched(t, ws, before)
}

func TestReconcileReaddsMissingRow(t *testing.T) {
	ws := t.TempDir()
	writeSnap(t, ws, "in-progress", "demo_alpha", "01ALPHA0000000000000000000", "alpha", "alpha", "in-progress", "2026-06-01T00:00:00Z")
	dbPath := filepath.Join(t.TempDir(), "work.db")
	if _, err := Rebuild(ws, dbPath); err != nil {
		t.Fatal(err)
	}
	db := openDBAt(t, dbPath)
	if err := db.Delete("01ALPHA0000000000000000000"); err != nil {
		t.Fatal(err)
	}
	if _, err := Reconcile(db, ws); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := db.Get("01ALPHA0000000000000000000"); !ok {
		t.Errorf("missing row not re-added by reconcile")
	}
}

func TestOpenRebuildsWhenAbsentAndReconcilesWhenHealthy(t *testing.T) {
	ws := t.TempDir()
	writeSnap(t, ws, "in-progress", "demo_alpha", "01ALPHA0000000000000000000", "alpha", "alpha", "in-progress", "2026-06-01T00:00:00Z")
	dbPath := filepath.Join(t.TempDir(), "work.db")

	// Absent -> rebuilt at the current version.
	db, _, err := Open(ws, dbPath)
	if err != nil {
		t.Fatalf("Open (absent): %v", err)
	}
	if v, _ := db.UserVersion(); v != projection.SchemaVersion {
		t.Errorf("user_version after rebuild = %d, want %d", v, projection.SchemaVersion)
	}
	db.Close()

	// Healthy current version -> reconcile only (row preserved, no drop of the real Work).
	db2, rep, err := Open(ws, dbPath)
	if err != nil {
		t.Fatalf("Open (healthy): %v", err)
	}
	defer db2.Close()
	if rep.Dropped != 0 {
		t.Errorf("healthy reconcile dropped %d rows", rep.Dropped)
	}
	if _, ok, _ := db2.Get("01ALPHA0000000000000000000"); !ok {
		t.Errorf("row lost on healthy Open")
	}
}

func TestRebuildRestoresWorksButNotProvenance(t *testing.T) {
	ws := t.TempDir()
	const id = "01ALPHA0000000000000000000"
	writeSnap(t, ws, "in-progress", "demo_alpha", id, "alpha", "alpha", "in-progress", "2026-06-01T00:00:00Z")
	dbPath := filepath.Join(t.TempDir(), "work.db")

	if _, err := Rebuild(ws, dbPath); err != nil {
		t.Fatal(err)
	}
	db := openDBAt(t, dbPath)
	if err := db.RecordProvenance(projection.Provenance{WorkID: id, Section: "links", Key: "a.b",
		SourceComponent: "p/l", SourceOperation: "discover", RecordedAt: "2026-06-01T00:00:01Z"}); err != nil {
		t.Fatal(err)
	}
	db.Close()

	if _, err := Rebuild(ws, dbPath); err != nil {
		t.Fatal(err)
	}
	db = openDBAt(t, dbPath)
	if _, ok, _ := db.Get(id); !ok {
		t.Fatal("Work not restored by the rebuild")
	}
	if got, _ := db.Provenance(id); len(got) != 0 {
		t.Errorf("rebuild invented provenance: %+v", got)
	}
}

func TestReconcileKeepsProvenanceOfExistingWorks(t *testing.T) {
	ws := t.TempDir()
	const id = "01ALPHA0000000000000000000"
	writeSnap(t, ws, "in-progress", "demo_alpha", id, "alpha", "alpha", "in-progress", "2026-06-01T00:00:00Z")
	dbPath := filepath.Join(t.TempDir(), "work.db")
	if _, err := Rebuild(ws, dbPath); err != nil {
		t.Fatal(err)
	}
	db := openDBAt(t, dbPath)
	if err := db.RecordProvenance(projection.Provenance{WorkID: id, Section: "meta", Key: "a.b",
		SourceComponent: "p/s", SourceOperation: "start", RecordedAt: "t"}); err != nil {
		t.Fatal(err)
	}

	if _, err := Reconcile(db, ws); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.Provenance(id); len(got) != 1 {
		t.Errorf("Reconcile's upsert cascaded provenance away: %+v", got)
	}
}

func TestSelectedSnapshotRow(t *testing.T) {
	for _, area := range []string{work.StatusInProgress, work.StatusArchived} {
		path := writeSnap(t, t.TempDir(), area, "demo_topic", "opaque-id", "topic", "topic", area, "2026-01-02T00:00:00Z")
		state, err := work.Read(path)
		if err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(path)
		row := SnapshotRow(state, filepath.Dir(path))
		if row.ID != state.Work.ID || row.RepoName != "demo" || row.SnapshotPath != path || row.LastAccessedAt != state.Work.LastAccessedAt {
			t.Fatal(row)
		}
		if (row.WorktreePath == "") != (area == work.StatusArchived) {
			t.Fatal(row)
		}
		after, _ := os.ReadFile(path)
		if string(before) != string(after) {
			t.Fatal("row conversion wrote snapshot")
		}
	}
}

// writeReview materializes a review directory with a valid snapshot.
func writeReview(t *testing.T, ws, dirName, id string) string {
	t.Helper()
	dir := filepath.Join(ws, work.AreaReviews, dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &work.State{
		Schema: work.Schema,
		Work: work.WorkSection{
			ID: id, Status: work.StatusInProgress, StartMode: work.StartModeReview,
			Starter: "s", Branch: "feat_x", BaseBranch: "main",
			BaseCommit: strings.Repeat("a", 40), HeadCommit: strings.Repeat("b", 40),
			CreatedAt: "2026-01-01T00:00:00Z", LastAccessedAt: "2026-01-02T00:00:00Z",
		},
	}
	s.SetLink(work.ReviewLinkKey, "https://example.com/pull/1", true)
	snap := filepath.Join(dir, "work-state.json")
	if err := work.Write(snap, s); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}
	return dir
}

func TestRebuildIndexesReviews(t *testing.T) {
	ws := t.TempDir()
	dir := writeReview(t, ws, "my_repo_pr-1", "01JB0000000000000000000001")
	dbPath := filepath.Join(t.TempDir(), "work.db")
	rep, err := Rebuild(ws, dbPath)
	if err != nil || rep.Indexed != 1 {
		t.Fatalf("Rebuild = %+v, %v", rep, err)
	}
	db, err := projection.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	row, ok, err := db.Get("01JB0000000000000000000001")
	if err != nil || !ok {
		t.Fatalf("Get = %v %v", ok, err)
	}
	if row.RepoName != "my_repo" || row.StartMode != work.StartModeReview || row.DirPath != dir || row.WorktreePath != filepath.Join(dir, "worktree") {
		t.Errorf("row = %+v", row)
	}
}
