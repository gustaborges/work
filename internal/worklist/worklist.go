package worklist

import (
	"time"

	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/reltime"
	"github.com/gustaborges/work/internal/starter"
	workstate "github.com/gustaborges/work/internal/work"
)

// WorkRow is the presentation model the resume and archive pickers render and
// the unit an explicit command-line target resolves to. It is derived from a
// projection row; it is not persisted.
type WorkRow struct {
	ID             string    // work.id (ULID)
	RepoName       string    // source repository name
	Slug           string    // user-chosen slug (not unique)
	Branch         string    // real branch name (may contain '/')
	Status         string    // "in-progress" | "archived"
	LastAccessedAt time.Time // parsed from the snapshot-authoritative column
	DirPath        string    // Work directory (in-progress or archived area)
	WorktreePath   string    // worktree path; "" for an archived Work
	SnapshotPath   string    // work-state.json path
	// DisplayName is "<repo>  <slug>" ("<repo>  <branch>" for a slug-less
	// Work), with "  (<id[:6]>)" appended only when
	// another row collides on (repo, slug, branch).
	DisplayName string
	// RelativeTime is a coarse "3 hours ago"-style phrase for LastAccessedAt.
	RelativeTime string
	// Link is the Work's first listed link, or nil. AttachLinks fills it.
	Link *Link
	// Review marks a disposable review, which only the review commands list.
	Review bool
	// Title and Author describe the reviewed pull request, when its Starter
	// said; only ListReviews fills them.
	Title, Author string
}

// Link is a saved link of a Work with what is known about it.
type Link struct {
	Key, Value string
	Details    workstate.LinkDetails
}

// AttachLinks sets each row's Link to the first of keys, in order, for which
// its snapshot holds a link. A snapshot that cannot be read leaves the row
// without one; the lists do not fail over it.
func AttachLinks(rows []WorkRow, keys []string) {
	if len(keys) == 0 {
		return
	}
	for i := range rows {
		state, err := workstate.Read(rows[i].SnapshotPath)
		if err != nil {
			continue
		}
		for _, key := range keys {
			if value := state.Links[key]; value != "" {
				rows[i].Link = &Link{Key: key, Value: value, Details: state.LinkDetails[key]}
				break
			}
		}
	}
}

// Outcome is the result of resolving an explicit id.
type Outcome string

const (
	// Resolved: the id names an in-progress Work.
	Resolved Outcome = "resolved"
	// NotFound: the id matches no Work.
	NotFound Outcome = "not-found"
	// Archived: the id names an archived Work (a valid Work, but not resumable).
	Archived Outcome = "archived"
	// Review: the id names a review, which work resume and work archive do not
	// accept.
	Review Outcome = "review"
)

// List returns the Work rows for the pickers, most-recently-accessed first with
// the ULID id breaking ties (a total order). includeArchived controls whether
// archived Works are included; the resume/archive pickers pass false, an
// explicit-target resolution passes true so Resolve can tell "archived" apart
// from "not found". RelativeTime is computed against the current time.
func List(db *projection.DB, includeArchived bool) ([]WorkRow, error) {
	var (
		works []projection.Work
		err   error
	)
	if includeArchived {
		works, err = db.List()
	} else {
		works, err = db.ListActive()
	}
	if err != nil {
		return nil, err
	}
	return Rows(works, time.Now().UTC()), nil
}

// ListReviews returns the review rows, most-recently-accessed first, each with
// the pull request's title and author read from its snapshot. A snapshot that
// cannot be read leaves them empty.
func ListReviews(db *projection.DB) ([]WorkRow, error) {
	works, err := db.ListReviews()
	if err != nil {
		return nil, err
	}
	rows := Rows(works, time.Now().UTC())
	for i := range rows {
		state, err := workstate.Read(rows[i].SnapshotPath)
		if err != nil {
			continue
		}
		rows[i].Title, _ = state.Meta[starter.ReviewTitleKey].(string)
		rows[i].Author, _ = state.Meta[starter.ReviewAuthorKey].(string)
	}
	return rows, nil
}

// Rows builds the presentation rows from projection rows, computing relative
// times against now and appending the short-id disambiguation suffix where
// (repo, slug, branch) is not unique. The input order is preserved.
func Rows(works []projection.Work, now time.Time) []WorkRow {
	type key struct{ repo, slug, branch string }
	counts := make(map[key]int, len(works))
	for _, w := range works {
		counts[key{w.RepoName, w.Slug, w.Branch}]++
	}

	out := make([]WorkRow, 0, len(works))
	for _, w := range works {
		last, _ := time.Parse(time.RFC3339, w.LastAccessedAt)
		// A contribution-mode Work has no slug; its branch is what identifies it.
		label := w.Slug
		if label == "" {
			label = w.Branch
		}
		name := w.RepoName + "  " + label
		if counts[key{w.RepoName, w.Slug, w.Branch}] > 1 && len(w.ID) >= 6 {
			name += "  (" + w.ID[:6] + ")"
		}
		out = append(out, WorkRow{
			ID:             w.ID,
			RepoName:       w.RepoName,
			Slug:           w.Slug,
			Branch:         w.Branch,
			Status:         w.Status,
			LastAccessedAt: last,
			DirPath:        w.DirPath,
			WorktreePath:   w.WorktreePath,
			SnapshotPath:   w.SnapshotPath,
			DisplayName:    name,
			Review:         w.StartMode == workstate.StartModeReview,
			RelativeTime:   reltime.Format(now.Sub(last)),
		})
	}
	return out
}

// Resolve matches rawID against work.id only — never a slug, branch, or path
// (FR-026). rows should be the full list (List with includeArchived true) so an
// archived target is reported as Archived rather than NotFound.
func Resolve(rows []WorkRow, rawID string) (WorkRow, Outcome) {
	for _, r := range rows {
		if r.ID == rawID {
			if r.Review {
				return r, Review
			}
			if r.Status == "archived" {
				return r, Archived
			}
			return r, Resolved
		}
	}
	return WorkRow{}, NotFound
}
