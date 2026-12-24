// Package workspace suggests, validates, and persists the workspace root — the
// directory under which materialized Works live (FR-006, FR-007, R8). It is
// kept separate from the source clones and from the Work home state directory.
package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"context"
	"github.com/gustaborges/work/internal/adminstate"
	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
)

// Subdirectories created under a workspace root.
const (
	InProgressDir = work.AreaInProgress
	ReviewsDir    = work.AreaReviews
	ArchivedDir   = work.AreaArchived
)

// SuggestDefault returns the suggested workspace root for a first run: ~/work
// (%USERPROFILE%\work on Windows).
func SuggestDefault() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locating home directory: %w", err)
	}
	return filepath.Join(home, "work"), nil
}

// Validate resolves raw and checks it can serve as a workspace root: it is (or
// can become) a writable directory and it is not inside any configured
// repository root. It returns the absolute path. An unrelated git repository
// enclosing the root is allowed — only overlap with a configured repository
// root is rejected.
func Validate(raw string, repositoryRoots []string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", diag.New(diag.Usage, "the workspace root is empty")
	}
	abs, err := absPath(trimmed)
	if err != nil {
		return "", diag.Newf(diag.Usage, "cannot resolve workspace root %q", raw)
	}

	info, statErr := os.Stat(abs)
	switch {
	case statErr == nil && !info.IsDir():
		return "", diag.Newf(diag.Usage, "workspace root %s is a file", raw)
	case statErr == nil:
		if !writable(abs) {
			return "", diag.Newf(diag.Usage, "workspace root %s is not writable", raw)
		}
	case errors.Is(statErr, fs.ErrNotExist):
		parent := firstExistingAncestor(abs)
		if !writable(parent) {
			return "", diag.Newf(diag.Usage, "cannot create workspace root %s: %s is not writable", raw, parent)
		}
	default:
		return "", diag.Newf(diag.Usage, "cannot inspect workspace root %s", raw)
	}

	// Reject overlap with any configured repository search root in either
	// direction — the workspace equal to or inside a root, or a root equal to
	// or inside the workspace (research R13, FR-020). An unrelated Git
	// repository merely enclosing the workspace root is not rejected; only
	// overlap with a *configured* root is.
	for _, root := range repositoryRoots {
		if overlaps, err := Overlaps(abs, root); err == nil && overlaps {
			return "", diag.Newf(diag.Usage,
				"workspace root %s overlaps repository root %s", raw, root)
		}
	}

	return abs, nil
}

// Canonical resolves symlinks on the longest existing prefix of abs and
// re-appends the remainder, so two paths can be compared for equality or
// containment even when one does not yet exist or differs only by a
// symlinked ancestor. abs must already be absolute.
func Canonical(abs string) string { return canonical(abs) }

// Overlaps reports whether a and b are the same directory, or one is nested
// within the other, compared on a canonical basis so a symlinked or
// short-named ancestor cannot hide the overlap (macOS /var -> /private/var,
// Windows 8.3 names). Used to keep the workspace root and repository search
// roots mutually exclusive in both directions (research R13, FR-020).
func Overlaps(a, b string) (bool, error) {
	aa, err := absPath(a)
	if err != nil {
		return false, err
	}
	bb, err := absPath(b)
	if err != nil {
		return false, err
	}
	ca, cb := canonical(aa), canonical(bb)
	return ca == cb || isSubpath(ca, cb) || isSubpath(cb, ca), nil
}

// Persist writes absRoot to config.workspace and creates the root's
// in-progress/, reviews/ and archived/ subdirectories. absRoot must already be validated.
func Persist(h workhome.Home, absRoot string) error {
	err := adminstate.WithWrite(context.Background(), h, "work start", func(s *adminstate.Session) error {
		root, err := Validate(absRoot, s.Config.RepositoryRoots)
		if err != nil {
			return err
		}
		s.Config.Workspace = root
		return nil
	})
	if err != nil {
		return err
	}

	return EnsureLayout(absRoot)
}

// EnsureLayout creates the area subdirectories of root.
func EnsureLayout(root string) error {
	for _, sub := range work.Areas {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			return diag.Wrapf(diag.MaterializationFailed, err, "cannot create %s under the workspace root", sub)
		}
	}
	return nil
}

// absPath expands a leading ~ and makes the path absolute, without resolving
// symlinks — the caller gets back something close to what it typed.
func absPath(raw string) (string, error) {
	p := raw
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if p == "~" {
			p = home
		} else {
			p = filepath.Join(home, p[2:])
		}
	}
	return filepath.Abs(p)
}

// canonical resolves symlinks on the longest existing prefix of abs and
// re-appends the remainder, so two paths can be compared for containment even
// when a not-yet-created path and an existing one differ only by a symlinked
// ancestor (macOS /var -> /private/var, Windows 8.3 short names).
func canonical(abs string) string {
	existing := abs
	var tail []string
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return abs
		}
		tail = append([]string{filepath.Base(existing)}, tail...)
		existing = parent
	}
	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return abs
	}
	return filepath.Join(append([]string{resolved}, tail...)...)
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".work-writetest-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

func firstExistingAncestor(p string) string {
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return ""
		}
		p = parent
	}
}

func isSubpath(ancestor, p string) bool {
	rel, err := filepath.Rel(ancestor, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "."
}
