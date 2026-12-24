package cli

import (
	"context"
	"errors"
	"os"
	"slices"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/projection"
	"github.com/gustaborges/work/internal/workcontext"
	"github.com/gustaborges/work/internal/workhome"
	"github.com/gustaborges/work/internal/worklist"
)

// The two ways a Work argument can name nothing.
var (
	errNoSuchTarget = errors.New("no Work has that id, and no such path exists")
	errOutsideWork  = errors.New("that path is not inside a Work")
)

// resolveTarget resolves a Work argument: an exact Work id first, otherwise an
// existing path to a Work directory, its worktree or anything inside either.
// It returns errNoSuchTarget or errOutsideWork when the argument names no Work,
// and the snapshot's own error when the Work it names cannot be read.
func resolveTarget(ctx context.Context, home workhome.Home, workspace, arg string) (workcontext.Context, error) {
	if arg == "" {
		return workcontext.Context{}, errNoSuchTarget
	}
	c, err := workcontext.ByID(ctx, workspace, arg, func(ctx context.Context, id string) string {
		return projection.LookupPathHint(ctx, home.DBFile(), id)
	})
	if diag.ExitCode(err) != diag.TargetNotFound.Code {
		return c, err
	}
	if _, serr := os.Stat(arg); serr != nil {
		return workcontext.Context{}, errNoSuchTarget
	}
	c, err = workcontext.Current(arg)
	if diag.ExitCode(err) == diag.TargetNotFound.Code {
		return workcontext.Context{}, errOutsideWork
	}
	return c, err
}

// knownWork reports whether an id is one of rows'.
func knownWork(rows []worklist.WorkRow) func(string) bool {
	return func(id string) bool {
		return slices.ContainsFunc(rows, func(r worklist.WorkRow) bool { return r.ID == id })
	}
}

// workIDFor turns a path argument into the id of the Work that holds it, for
// commands that look Works up by id. Anything else, known ids included, is
// returned unchanged so the command reports it as it always has.
func workIDFor(known func(id string) bool, arg string) string {
	if arg == "" || known(arg) {
		return arg
	}
	if _, err := os.Stat(arg); err != nil {
		return arg
	}
	c, err := workcontext.Current(arg)
	if err != nil {
		return arg
	}
	return c.State.Work.ID
}
