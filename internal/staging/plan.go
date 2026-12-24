package staging

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// RefusalReason says why an Importer's output was refused.
type RefusalReason string

// The reasons a plan is refused.
const (
	// Exists: a file's destination already exists and the running Importer does
	// not own it, or a directory's destination exists and is not a directory.
	Exists RefusalReason = "exists"
	// Modified: the running Importer wrote the destination, but its content is
	// no longer what was recorded.
	Modified RefusalReason = "modified"
	// ReservedPath: the destination is the worktree, something inside it, or
	// the Work's snapshot.
	ReservedPath RefusalReason = "reserved-path"
	// NotRegular: the entry is neither a regular file nor a directory
	// (symlinks included).
	NotRegular RefusalReason = "not-regular"
	// EscapesWork: the deepest existing part of the destination resolves to a
	// place outside the Work directory.
	EscapesWork RefusalReason = "escapes-work"
)

// Refusal is the error Build returns when any staged entry is unsafe. It names
// the offending relative path (slash-separated) and never any content.
type Refusal struct {
	Rel    string
	Reason RefusalReason
}

// Error names the refused relative path and why; it never includes content.
func (r *Refusal) Error() string {
	var what string
	switch r.Reason {
	case Exists:
		what = "already exists"
	case Modified:
		what = "was changed since it was imported"
	case ReservedPath:
		what = "is reserved for Work"
	case NotRegular:
		what = "is not a regular file or a directory"
	case EscapesWork:
		what = "would land outside the Work directory"
	default:
		what = string(r.Reason)
	}
	return fmt.Sprintf("staging: %q %s", r.Rel, what)
}

// Item is one directory or file the plan would create, or one file it would
// replace.
type Item struct {
	// Rel is the slash-separated path relative to the stage and to the Work.
	Rel string
	// Src is the staged path; Dest is where it will be created.
	Src, Dest string
	IsDir     bool
	// Replaces is the recorded SHA-256 of the existing file this item replaces;
	// empty when the item is newly created.
	Replaces string
}

// Plan is what incorporating a stage would create or replace, parents before
// children. Files whose content would not change are not part of it.
type Plan struct {
	Items []Item
	dirs  map[string]os.FileInfo
}

// Build walks the stage read-only and returns the plan for adding its content
// beneath workDir. owned maps each slash-separated path the running Importer
// wrote to the SHA-256 it wrote; only such a file, still unchanged, may be
// replaced. If any entry is unsafe it returns a *Refusal for the first
// one in path order and the plan is unusable; nothing on disk is changed
// either way.
//
// The Work directory is <workspace>/in-progress/<repo>_<branch>, the directory
// that holds worktree/ and work-state.json.
func Build(stageDir, workDir string, owned map[string]string) (Plan, error) {
	root, err := filepath.EvalSymlinks(workDir)
	if err != nil {
		return Plan{}, fmt.Errorf("staging: resolving the Work directory: %w", err)
	}

	var items []Item
	dirs := map[string]os.FileInfo{}
	rootInfo, err := lstatIdentity(root)
	if err != nil {
		return Plan{}, err
	}
	dirs[workDir] = rootInfo
	walkErr := filepath.WalkDir(stageDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == stageDir {
			return nil
		}
		rel, err := filepath.Rel(stageDir, path)
		if err != nil {
			return err
		}
		item := Item{Rel: filepath.ToSlash(rel), Src: path, Dest: filepath.Join(workDir, rel), IsDir: d.IsDir()}
		if reason, refused := refuse(item, d, root); refused {
			recorded, ok := owned[item.Rel]
			if reason != Exists || item.IsDir || !ok || !isRegular(item.Dest) {
				return &Refusal{Rel: item.Rel, Reason: reason}
			}
			current, err := checkOwned(item.Rel, item.Dest, recorded)
			if err != nil {
				return err
			}
			staged, err := hashFile(item.Rel, item.Src)
			if err != nil {
				return err
			}
			if staged == current {
				return nil
			}
			item.Replaces = recorded
		}
		if item.IsDir {
			info, err := lstatIdentity(item.Dest)
			if err == nil {
				for path, previous := range dirs {
					if path != item.Dest && os.SameFile(previous, info) {
						return &Refusal{Rel: item.Rel, Reason: Exists}
					}
				}
				dirs[item.Dest] = info
			}
		}
		items = append(items, item)
		return nil
	})
	if walkErr != nil {
		return Plan{}, walkErr
	}

	// Directories first, so every file lands in a directory that exists.
	slices.SortStableFunc(items, func(a, b Item) int {
		switch {
		case a.IsDir && !b.IsDir:
			return -1
		case !a.IsDir && b.IsDir:
			return 1
		}
		return strings.Compare(a.Rel, b.Rel)
	})
	return Plan{Items: items, dirs: dirs}, nil
}

// lstatIdentity captures identity now. On Windows, Lstat defers loading the
// file ID until SameFile is called; waiting until rollback could capture a
// replacement at the original path instead of the entry we created.
func lstatIdentity(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, info) {
		return nil, fmt.Errorf("staging: cannot capture file identity: %s", path)
	}
	return info, nil
}

// refuse applies the refusal matrix to one staged entry.
func refuse(it Item, d fs.DirEntry, resolvedWork string) (RefusalReason, bool) {
	first, _, _ := strings.Cut(it.Rel, "/")
	if strings.EqualFold(first, "worktree") || strings.EqualFold(it.Rel, "work-state.json") {
		return ReservedPath, true
	}
	if t := d.Type(); !t.IsRegular() && !t.IsDir() {
		return NotRegular, true
	}
	if escapes(it.Dest, resolvedWork) {
		return EscapesWork, true
	}
	info, err := os.Lstat(it.Dest)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", false
	case err != nil:
		return Exists, true
	case it.IsDir && info.IsDir():
		return "", false // merged into
	}
	return Exists, true
}

// escapes reports whether the deepest existing part of dest resolves outside
// the (already resolved) Work directory, which is how a symlink inside the
// Work could redirect a write elsewhere.
func escapes(dest, resolvedWork string) bool {
	for p := dest; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(p); err == nil {
			resolved, err := filepath.EvalSymlinks(p)
			if err != nil {
				return true
			}
			rel, err := filepath.Rel(resolvedWork, resolved)
			return err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
		}
		if p == filepath.Dir(p) {
			return true
		}
	}
}

func isRegular(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

// checkOwned verifies that dest is still the regular file whose content was
// recorded, and returns its hash.
func checkOwned(rel, dest, recorded string) (string, error) {
	current, err := hashFile(rel, dest)
	if errors.Is(err, fs.ErrNotExist) {
		return "", &Refusal{Rel: rel, Reason: Modified}
	}
	if err != nil {
		return "", err
	}
	if current != recorded {
		return "", &Refusal{Rel: rel, Reason: Modified}
	}
	return current, nil
}

// openRegular opens path only if it is a regular file, so a symlink or special
// file put there is never followed or read.
func openRegular(rel, path string) (*os.File, fs.FileInfo, error) {
	before, err := lstatIdentity(path)
	if err != nil {
		return nil, nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, nil, &Refusal{Rel: rel, Reason: NotRegular}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err == nil && !os.SameFile(before, info) {
		err = &Refusal{Rel: rel, Reason: NotRegular}
	}
	if err != nil {
		return nil, nil, errors.Join(err, f.Close())
	}
	return f, info, nil
}

func hashFile(rel, path string) (string, error) {
	f, _, err := openRegular(rel, path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
