package staging

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Applied owns newly created entries, and the originals of replaced files,
// until Commit or a complete Rollback. Failed removals and restores remain owned
// and may be retried independently of cancellation.
type Applied struct {
	// Created counts the files and directories that did not exist before;
	// Replaced counts the files whose content changed.
	Created, Replaced int
	// Written maps each file created or replaced, by its slash-separated path,
	// to the SHA-256 of the bytes written to it.
	Written  map[string]string
	undo     []undoEntry
	terminal string
	remove   func(string) error
	owned    map[string]os.FileInfo
}

// undoEntry is a created path, or a replaced one when backup holds its original.
type undoEntry struct {
	path, backup string
	original     os.FileInfo
}

// backupPattern names the sibling that keeps a replaced file's original.
const backupPattern = ".work-backup-*"

// Unresolved returns paths still owned by this application.
func (a *Applied) Unresolved() []string {
	var paths []string
	for _, e := range a.undo {
		paths = append(paths, e.path)
	}
	return paths
}

// Commit relinquishes undo ownership and deletes the originals of replaced
// files. An original that cannot be deleted is left behind: the commit has
// already happened. Repeated commits are harmless.
func (a *Applied) Commit() error {
	if a.terminal == "rollback" {
		return fmt.Errorf("staging: cannot commit rolled back output")
	}
	a.terminal = "commit"
	for _, e := range a.undo {
		if e.backup == "" {
			continue
		}
		if current, err := os.Lstat(e.backup); err == nil && os.SameFile(e.original, current) {
			_ = a.removeFunc()(e.backup)
		}
	}
	a.undo = nil
	return nil
}

// Rollback removes only this application's entries, children before parents,
// and puts replaced files back.
func (a *Applied) Rollback() error {
	if a.terminal == "commit" {
		return fmt.Errorf("staging: cannot roll back committed output")
	}
	var failures []error
	var remaining []undoEntry
	for i := len(a.undo) - 1; i >= 0; i-- {
		if err := a.revert(a.undo[i]); err != nil {
			failures = append(failures, err)
			remaining = append([]undoEntry{a.undo[i]}, remaining...)
		}
	}
	a.undo = remaining
	if len(remaining) == 0 {
		a.terminal = "rollback"
	}
	return errors.Join(failures...)
}

func (a *Applied) revert(e undoEntry) error {
	owned := a.owned[e.path]
	current, err := os.Lstat(e.path)
	// Without a recorded identity, whatever now sits where a replaced file was
	// is not ours to overwrite.
	if err == nil && (owned != nil && !os.SameFile(owned, current) || owned == nil && e.backup != "") {
		return fmt.Errorf("staging: owned path changed: %s", e.path)
	}
	if owned != nil || e.backup == "" {
		if err := a.removeFunc()(e.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("staging: removing %s: %w", e.path, err)
		}
	}
	if e.backup == "" {
		return nil
	}
	if err := os.Rename(e.backup, e.path); err != nil {
		return fmt.Errorf("staging: restoring %s from %s: %w", e.path, e.backup, err)
	}
	return nil
}

func (a *Applied) removeFunc() func(string) error {
	if a.remove != nil {
		return a.remove
	}
	return os.Remove
}

// setAside moves the file at path to a backup sibling. The name is reserved
// first so the rename cannot land on a file that was already there.
func setAside(path string) (undoEntry, error) {
	original, err := lstatIdentity(path)
	if err != nil {
		return undoEntry{}, err
	}
	reserved, err := os.CreateTemp(filepath.Dir(path), backupPattern)
	if err != nil {
		return undoEntry{}, err
	}
	backup := reserved.Name()
	if err := reserved.Close(); err != nil {
		return undoEntry{}, errors.Join(err, os.Remove(backup))
	}
	if err := os.Rename(path, backup); err != nil {
		return undoEntry{}, errors.Join(err, os.Remove(backup))
	}
	return undoEntry{path: path, backup: backup, original: original}, nil
}

// ApplyContext copies in bounded chunks, retaining undo even on failure.
// The caller must roll back a failed application or commit a successful one.
func (p Plan) ApplyContext(ctx context.Context) (*Applied, error) {
	a := &Applied{owned: map[string]os.FileInfo{}, Written: map[string]string{}}
	dirs := make(map[string]os.FileInfo, len(p.dirs))
	for path, info := range p.dirs {
		dirs[path] = info
	}
	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		for path, info := range dirs {
			latest, err := os.Lstat(path)
			if err != nil {
				return err
			}
			if !latest.IsDir() || !os.SameFile(info, latest) {
				return &Refusal{Rel: filepath.Base(path), Reason: Exists}
			}
		}
		return nil
	}
	for i, it := range p.Items {
		if err := check(); err != nil {
			return a, err
		}
		if i == injectedFailure() {
			return a, fmt.Errorf("staging: injected failure at item %d", i)
		}
		if it.IsDir {
			err := os.Mkdir(it.Dest, 0755)
			if errors.Is(err, fs.ErrExist) {
				if _, known := dirs[it.Dest]; !known {
					return a, &Refusal{Rel: it.Rel, Reason: Exists}
				}
				continue
			}
			if err != nil {
				return a, err
			}
			a.undo = append(a.undo, undoEntry{path: it.Dest})
			a.Created++
			info, err := lstatIdentity(it.Dest)
			if err != nil {
				return a, err
			}
			// Native aliases of a previously created directory must never merge.
			for path, previous := range dirs {
				if path != it.Dest && os.SameFile(previous, info) {
					return a, &Refusal{Rel: it.Rel, Reason: Exists}
				}
			}
			dirs[it.Dest] = info
			a.owned[it.Dest] = info
		} else {
			var keepMode *fs.FileMode
			if it.Replaces != "" {
				// Checked again here: the file may have been edited since the plan.
				if _, err := checkOwned(it.Rel, it.Dest, it.Replaces); err != nil {
					return a, err
				}
				entry, err := setAside(it.Dest)
				if err != nil {
					return a, err
				}
				a.undo = append(a.undo, entry)
				perm := entry.original.Mode().Perm()
				keepMode = &perm
			}
			made, sum, err := copyExclusiveContext(ctx, it, keepMode)
			if made {
				if it.Replaces == "" {
					a.undo = append(a.undo, undoEntry{path: it.Dest})
					a.Created++
				} else {
					a.Replaced++
				}
				owned, identityErr := lstatIdentity(it.Dest)
				if identityErr != nil {
					return a, errors.Join(err, identityErr)
				}
				a.owned[it.Dest] = owned
			}
			if err != nil {
				if errors.Is(err, fs.ErrExist) {
					return a, &Refusal{Rel: it.Rel, Reason: Exists}
				}
				return a, err
			}
			a.Written[it.Rel] = sum
		}
	}
	return a, check()
}

// Incorporate preserves the automatic caller's apply/commit interface.
func (p Plan) Incorporate() (int, error) {
	a, err := p.ApplyContext(context.Background())
	if err != nil {
		return 0, errors.Join(err, a.Rollback())
	}
	return a.Created, a.Commit()
}

// copyExclusiveContext creates it.Dest from the staged file and reports
// whether it was created, and the hash of what was written. keepMode, when set,
// overrides the permission bits, umask included.
func copyExclusiveContext(ctx context.Context, it Item, keepMode *fs.FileMode) (bool, string, error) {
	in, info, err := openRegular(it.Rel, it.Src)
	if err != nil {
		return false, "", err
	}
	defer in.Close()
	if err := ctx.Err(); err != nil {
		return false, "", err
	}
	perm := info.Mode().Perm()
	if keepMode != nil {
		perm = *keepMode
	}
	out, err := os.OpenFile(it.Dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return false, "", err
	}
	if keepMode != nil {
		if err := os.Chmod(it.Dest, perm); err != nil {
			return true, "", errors.Join(err, out.Close())
		}
	}
	h := sha256.New()
	buf := make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return true, "", errors.Join(err, out.Close())
		}
		n, readErr := in.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return true, "", errors.Join(err, out.Close())
			}
			h.Write(buf[:n])
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return true, "", errors.Join(readErr, out.Close())
		}
	}
	return true, hex.EncodeToString(h.Sum(nil)), out.Close()
}

func injectedFailure() int {
	v, ok := strings.CutPrefix(os.Getenv("WORK_FAIL_AT"), "incorporate:")
	if !ok {
		return -1
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return -1
	}
	return n
}
