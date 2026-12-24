package review

import (
	"context"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/work"
	"github.com/gustaborges/work/internal/workhome"
)

// Why Prune left a finished review where it was.
const (
	SkippedBusy    = "it is in use"
	SkippedCurrent = "this terminal is inside it"
)

// Skipped is a finished review Prune did not delete.
type Skipped struct {
	Area   Area
	Reason string
}

// Prune deletes, through Remove, every review whose saved pull request status
// is final, discarding local changes with it. It checks nothing itself: the
// statuses are whatever the snapshots say. A review whose lock is held or that
// holds the current directory is skipped. An error stops the run; removed still
// lists what was deleted before it.
func Prune(ctx context.Context, h workhome.Home, workspaceRoot string) (removed []Area, skipped []Skipped, err error) {
	areas, err := List(workspaceRoot)
	if err != nil {
		return nil, nil, err
	}
	for _, a := range areas {
		if !finished(a) {
			continue
		}
		if HoldsCurrentDir(a.Dir) {
			skipped = append(skipped, Skipped{a, SkippedCurrent})
			continue
		}
		done, err := prune(ctx, h, workspaceRoot, a)
		switch {
		case diag.ExitCode(err) == diag.ReviewBusy.Code:
			skipped = append(skipped, Skipped{a, SkippedBusy})
		case err != nil:
			return removed, skipped, err
		case done.State != nil:
			removed = append(removed, done)
		}
	}
	return removed, skipped, nil
}

// prune removes a under its lock, reading it again since a command that held
// the lock may have rebuilt it. It returns the zero Area when there is nothing
// left to remove.
func prune(ctx context.Context, h workhome.Home, workspaceRoot string, a Area) (Area, error) {
	unlock, err := Lock(ctx, h, workspaceRoot, a.Link())
	if err != nil {
		return Area{}, err
	}
	defer unlock()
	current, err := Load(a.Dir)
	if err != nil || !finished(current) {
		return Area{}, nil
	}
	if err := Remove(ctx, h, workspaceRoot, current); err != nil {
		return Area{}, err
	}
	return current, nil
}

func finished(a Area) bool {
	status := a.State.LinkDetails[work.ReviewLinkKey].Status
	return status != nil && status.Final
}
