package adminstate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/jsonx"
	"github.com/gustaborges/work/internal/lockfile"
	"github.com/gustaborges/work/internal/pluginid"
	"github.com/gustaborges/work/internal/workhome"
)

// Preflight is called only after mutating grammar and required flags have
// been validated. It never performs semantic lookup for the new operation.
func Preflight(ctx context.Context, h workhome.Home) ([]string, error) {
	release, err := acquire(ctx, h, lockfile.DefaultTimeout)
	if err != nil {
		return nil, err
	}
	defer release()
	recovered, err := recoverLocked(h)
	reportRecovery(ctx, recovered)
	return recovered, err
}
func loadJournal(h workhome.Home, id string) (*Journal, error) {
	dir, err := h.TransactionDir(id)
	if err != nil {
		return nil, recoveryError(err)
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, recoveryError(errors.New("invalid transaction directory"))
	}
	path := filepath.Join(dir, "journal.json")
	info, err = os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, recoveryError(errors.New("invalid transaction journal"))
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, recoveryError(err)
	}
	var j Journal
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(&j) != nil || jsonx.TrailingData(dec) || j.Schema != ControlSchema || j.ID != id || (j.Phase != "prepared" && j.Phase != "committed") || j.Operation == "" || len(j.Files)+len(j.Moves) == 0 {
		return nil, recoveryError(errors.New("malformed transaction journal"))
	}
	names := map[string]bool{}
	for _, f := range j.Files {
		if !slices.Contains(imageNames, f.Name) || names[f.Name] {
			return nil, recoveryError(errors.New("unsafe journal image"))
		}
		names[f.Name] = true
		for _, i := range []Image{f.Before, f.After} {
			if (i.Exists && (digest(i.Bytes) != i.Digest || !json.Valid(i.Bytes))) || (!i.Exists && (len(i.Bytes) != 0 || i.Digest != "")) {
				return nil, recoveryError(errors.New("corrupt journal image"))
			}
		}
	}
	seen := map[pluginid.Provider]bool{}
	for _, m := range j.Moves {
		validStage := workhome.IsStageName(m.Stage) && m.AfterDigest != ""
		if m.Remove {
			validStage = m.Stage == "" && m.AfterDigest == ""
		}
		if m.Provider.Validate() != nil || seen[m.Provider] || !validStage || (m.BeforeExists != (m.BeforeDigest != "")) {
			return nil, recoveryError(errors.New("unsafe package journal"))
		}
		seen[m.Provider] = true
	}
	return &j, nil
}
func recoverLocked(h workhome.Home) ([]string, error) {
	c, err := loadControl(h)
	if err != nil {
		return nil, err
	}
	var recovered []string
	if c.Status == "pending" {
		j, err := loadJournal(h, *c.TransactionID)
		if err != nil {
			return nil, err
		}
		if j.Phase == "prepared" {
			err = restoreBefore(h, j)
		} else {
			err = restoreAfter(h, j)
		}
		if err != nil {
			return nil, recoveryError(err)
		}
		if err = saveJSON(h.AdministrationFile(), Control{Schema: ControlSchema, Epoch: c.Epoch + 1, Status: "stable"}); err != nil {
			return nil, recoveryError(err)
		}
		recovered = append(recovered, j.Operation)
		if err = cleanup(h, j); err != nil {
			return recovered, committedError(err)
		}
	}
	// Unreferenced evidence is cleanup-only. It can never restore live state.
	entries, err := os.ReadDir(h.AdministrationDir())
	if errors.Is(err, os.ErrNotExist) {
		return recovered, collectOrphans(h)
	}
	if err != nil {
		return recovered, recoveryError(err)
	}
	for _, e := range entries {
		// A process can die before its prepared journal is published. With no
		// pending reference, an owned directory without a journal is abandoned.
		dir, pathErr := h.TransactionDir(e.Name())
		if pathErr != nil || !e.IsDir() {
			return recovered, recoveryError(errors.New("unsafe recovery directory"))
		}
		info, statErr := os.Lstat(dir)
		if statErr != nil || info.Mode()&os.ModeSymlink != 0 {
			return recovered, recoveryError(errors.New("unsafe recovery directory"))
		}
		if _, statErr = os.Lstat(filepath.Join(dir, "journal.json")); errors.Is(statErr, os.ErrNotExist) {
			if err := os.RemoveAll(dir); err != nil {
				return recovered, recoveryError(err)
			}
			continue
		}
		j, err := loadJournal(h, e.Name())
		if err != nil {
			return recovered, err
		}
		if err = cleanup(h, j); err != nil {
			return recovered, committedError(err)
		}
		recovered = append(recovered, j.Operation)
	}
	return recovered, collectOrphans(h)
}
func exists(path string) bool { _, err := os.Lstat(path); return err == nil }
func verifyTree(path, want string) error {
	got, err := treeDigest(path)
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("package recovery evidence does not match journal")
	}
	return nil
}
func restoreBefore(h workhome.Home, j *Journal) error {
	ctx, cancel := context.WithTimeout(context.Background(), lockfile.DefaultTimeout)
	defer cancel()
	return restoreBeforeContext(ctx, h, j)
}
func restoreBeforeContext(ctx context.Context, h workhome.Home, j *Journal) error {
	for i := len(j.Moves) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		m := j.Moves[i]
		dest, err := h.PackageRoot(m.Provider)
		if err != nil {
			return err
		}
		backup, err := h.BackupPath(j.ID, m.Provider)
		if err != nil {
			return err
		}
		if m.BeforeExists {
			if exists(backup) {
				if err := verifyTree(backup, m.BeforeDigest); err != nil {
					return err
				}
				if exists(dest) {
					if err := verifyTree(dest, m.AfterDigest); err != nil {
						return err
					}
					if err := os.RemoveAll(dest); err != nil {
						return err
					}
				}
				if err := ensureNamespace(h, m.Provider.Marketplace); err != nil {
					return err
				}
				if err := os.Rename(backup, dest); err != nil {
					return err
				}
			} else if err := verifyTree(dest, m.BeforeDigest); err != nil {
				return err
			}
		} else if exists(dest) {
			if err := verifyTree(dest, m.AfterDigest); err != nil {
				return err
			}
			if err := os.RemoveAll(dest); err != nil {
				return err
			}
			pruneNamespace(h, m.Provider.Marketplace)
		}
	}
	for _, f := range j.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := writeImage(statePath(h, f.Name), f.Before); err != nil {
			return err
		}
	}
	return nil
}
func restoreAfter(h workhome.Home, j *Journal) error {
	ctx, cancel := context.WithTimeout(context.Background(), lockfile.DefaultTimeout)
	defer cancel()
	return restoreAfterContext(ctx, h, j)
}
func restoreAfterContext(ctx context.Context, h workhome.Home, j *Journal) error {
	for _, m := range j.Moves {
		if err := ctx.Err(); err != nil {
			return err
		}
		dest, err := h.PackageRoot(m.Provider)
		if err != nil {
			return err
		}
		if m.Remove {
			if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
				return errors.New("committed removal has unexpected package evidence")
			}
			continue
		}
		if err := verifyTree(dest, m.AfterDigest); err != nil {
			return fmt.Errorf("committed package evidence missing: %w", err)
		}
	}
	for _, f := range j.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := writeImage(statePath(h, f.Name), f.After); err != nil {
			return err
		}
	}
	return nil
}
func cleanup(h workhome.Home, j *Journal) error {
	for _, m := range j.Moves {
		backup, err := h.BackupPath(j.ID, m.Provider)
		if err != nil {
			return err
		}
		paths := []string{backup}
		if !m.Remove {
			paths = append(paths, filepath.Join(h.PluginsDir(), m.Stage))
		}
		for _, p := range paths {
			if err := os.RemoveAll(p); err != nil {
				return err
			}
		}
		if m.Remove {
			pruneNamespace(h, m.Provider.Marketplace)
		}
	}
	dir, err := h.TransactionDir(j.ID)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

type recoveryObserverKey struct{}

func WithRecoveryObserver(ctx context.Context, observe func(string)) context.Context {
	return context.WithValue(ctx, recoveryObserverKey{}, observe)
}
func reportRecovery(ctx context.Context, operations []string) {
	if observe, ok := ctx.Value(recoveryObserverKey{}).(func(string)); ok {
		for _, op := range operations {
			observe(op)
		}
	}
}

// recoveryCommand maps a journal operation label to the command the user can
// rerun. Labels that are not direct user commands (automatic setup, start)
// fall back to generic wording rather than naming a command nobody typed.
func recoveryCommand(operation string) string {
	words := strings.Fields(operation)
	if len(words) >= 4 && words[0] == "work" && words[1] == "plugin" && words[2] == "marketplace" {
		switch words[3] {
		case "add", "upgrade", "remove":
			return "work plugin marketplace " + words[3]
		}
	}
	if rest, ok := strings.CutPrefix(operation, "work repository backlog "); ok {
		switch rest {
		case "provider set", "view add", "view override", "view hide", "view show", "view remove", "view order", "view prefer", "reset":
			return operation
		}
	}
	if operation == "work backlog" {
		return operation
	}
	if len(words) >= 3 && words[0] == "work" {
		switch words[1] + " " + words[2] {
		case "plugin add", "plugin remove", "plugin update", "plugin enable", "plugin disable", "repository policy", "repository root", "convention set":
			return "work " + words[1] + " " + words[2]
		}
	}
	return "the interrupted administrative command"
}

// Only known command words enter the public recovery hint. Journal contents,
// source credentials and filesystem evidence remain private diagnostics.
func pendingReadError(h workhome.Home, c Control) error {
	j, err := loadJournal(h, *c.TransactionID)
	if err != nil {
		return err
	}
	command := recoveryCommand(j.Operation)
	return diag.New(diag.AdministrationRecoveryRequired, "administration needs recovery; rerun "+command+" with its original arguments and required flags")
}
