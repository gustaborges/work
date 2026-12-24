// Package review owns the life of a review area: finding it, fetching the pull
// request into it, creating or rebuilding it and deleting it. It knows nothing
// about plugins or terminals.
package review

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/lockfile"
	"github.com/gustaborges/work/internal/reconcile"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
)

// maxNameBytes keeps a review folder within what a filesystem accepts, leaving
// room for the repository name and the disambiguating hash.
const maxNameBytes = 100

const snapshotName = "work-state.json"

// Area is one review area on disk.
type Area struct {
	// Dir is the Work directory, directly under <workspace>/reviews.
	Dir   string
	State *work.State
}

// Worktree is where the pull request's code is checked out.
func (a Area) Worktree() string { return filepath.Join(a.Dir, "worktree") }

// SnapshotPath is the area's work-state.json.
func (a Area) SnapshotPath() string { return filepath.Join(a.Dir, snapshotName) }

// Link is the reviewed pull request, which identifies the review.
func (a Area) Link() string { return a.State.Links[work.ReviewLinkKey] }

// RepoName is the name of the clone the area came from.
func (a Area) RepoName() string { return reconcile.SnapshotRow(a.State, a.Dir).RepoName }

// Root is the directory that holds the review areas of a workspace.
func Root(workspace string) string { return filepath.Join(workspace, work.AreaReviews) }

// Load reads the review area at dir. It refuses anything that is not a review:
// a symlinked directory or snapshot, or another kind of Work.
func Load(dir string) (Area, error) {
	for path, isDir := range map[string]bool{dir: true, filepath.Join(dir, snapshotName): false} {
		info, err := os.Lstat(path)
		if err != nil {
			return Area{}, err
		}
		if isDir != info.IsDir() || (!isDir && !info.Mode().IsRegular()) {
			return Area{}, errors.New("review: not a review area")
		}
	}
	s, err := work.Read(filepath.Join(dir, snapshotName))
	if err != nil {
		return Area{}, err
	}
	if err := s.Validate(); err != nil {
		return Area{}, err
	}
	if s.Work.StartMode != work.StartModeReview {
		return Area{}, errors.New("review: not a review area")
	}
	return Area{Dir: dir, State: s}, nil
}

// List returns every readable review area of the workspace, by folder name.
// Unreadable folders are skipped.
func List(workspace string) ([]Area, error) {
	entries, err := os.ReadDir(Root(workspace))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, diag.Wrap(diag.SnapshotUnreadable, err, "cannot list the reviews of the workspace")
	}
	var out []Area
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if a, err := Load(filepath.Join(Root(workspace), e.Name())); err == nil {
			out = append(out, a)
		}
	}
	return out, nil
}

// Find returns the review of link, if the workspace has one.
func Find(workspace, link string) (Area, bool, error) {
	areas, err := List(workspace)
	if err != nil {
		return Area{}, false, err
	}
	for _, a := range areas {
		if a.Link() == link {
			return a, true, nil
		}
	}
	return Area{}, false, nil
}

// NewDir names the folder of a new review: "<repo>_<name>", where name is what
// the Starter gave, or else the branch and a short hash of the link. The hash is
// also appended when the folder is already taken.
func NewDir(workspace, repo, name, branch, link string) (string, error) {
	sum := sha256.Sum256([]byte(link))
	hash := hex.EncodeToString(sum[:4])
	part, hashed := safeName(name), false
	if part == "" {
		part, hashed = strings.TrimPrefix(safeName(branch)+"-"+hash, "-"), true
	}
	candidates := []string{repo + "_" + part}
	if !hashed {
		candidates = append(candidates, repo+"_"+part+"-"+hash)
	}
	for _, c := range candidates {
		dir := filepath.Join(Root(workspace), c)
		_, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return dir, nil
		}
		if err != nil {
			return "", diag.Wrapf(diag.DestinationUnavailable, err, "cannot inspect the target directory: %s", dir)
		}
	}
	return "", diag.Newf(diag.DestinationUnavailable, "the target directory already exists: %s", filepath.Join(Root(workspace), candidates[0]))
}

// safeName turns a Starter's name into a path segment holding only letters,
// digits, '.' and '-', so the last '_' of a folder always ends the repository.
func safeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '-' {
			r = '-'
		}
		if b.Len()+len(string(r)) > maxNameBytes {
			break
		}
		b.WriteRune(r)
	}
	// A trailing dot is dropped by Windows.
	return strings.TrimRight(b.String(), ".")
}

// Key identifies the review of link in a workspace: it names its lock and its
// private refs.
func Key(workspace, link string) string {
	sum := sha256.Sum256([]byte(workspace + "\x00" + link))
	return hex.EncodeToString(sum[:])
}

// Lock takes the review's lock without waiting, failing with review-busy when
// another command holds it. It covers rebuild, reviewer session, removal and
// prune, and is taken before the administrative and per-Work locks, never while
// holding them.
func Lock(ctx context.Context, h workhome.Home, workspace, link string) (func(), error) {
	release, err := lockfile.AcquireContext(ctx, h.LockPath("review-"+Key(workspace, link)), time.Millisecond)
	switch {
	case errors.Is(err, lockfile.ErrTimeout):
		return nil, diag.New(diag.ReviewBusy, "the review is in use by another work command").
			WithSummary("This review is in use.").
			WithHint("Close the reviewer open on it, or wait for the other command, then retry.")
	case ctx.Err() != nil:
		return nil, diag.Wrap(diag.Cancelled, ctx.Err(), "review cancelled")
	case err != nil:
		return nil, diag.Wrap(diag.MaterializationFailed, err, "cannot lock the review")
	}
	return release, nil
}
