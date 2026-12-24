// Package reporesolve turns a SOURCE argument into local repository candidates:
// Starter selection, guarded Starter invocation, response validation and then
// path validation or the Locator policy. `work start` and repository backlogs
// share it so both select the same repository.
package reporesolve

import (
	"context"
	"path/filepath"

	"github.com/gustaborges/work/internal/diag"
	"github.com/gustaborges/work/internal/locator"
	"github.com/gustaborges/work/internal/registry"
	"github.com/gustaborges/work/internal/reporef"
	"github.com/gustaborges/work/internal/starter"
	"github.com/gustaborges/work/internal/workhome"
)

// Deps are the collaborators of one resolution.
type Deps struct {
	Home     workhome.Home
	Registry *registry.Registry
	Locator  locator.Deps
	// Choose settles a Starter pattern collision. Its error is returned as is.
	Choose func(context.Context, []registry.Component) (registry.Component, error)
}

// Result is a resolved source. Either Path is set, or Candidates holds two or
// more clones the caller must choose between.
type Result struct {
	Starter    registry.Component
	Reference  starter.Reference
	Path       string
	Name       string
	Candidates []locator.Candidate
}

// Resolve resolves source: Reference followed by Locate. Retryable reports
// whether a returned error can be corrected by giving another source. On error,
// Result.Starter is still set once a Starter was chosen.
func Resolve(ctx context.Context, d Deps, source string) (Result, error) {
	r, err := Reference(ctx, d, source)
	if err != nil {
		return r, err
	}
	located, err := Locate(ctx, d, r.Reference)
	located.Starter, located.Reference = r.Starter, r.Reference
	return located, err
}

// Reference matches a Starter to source, invokes it and validates its
// response. Only Starter and Reference of the Result are set; no repository is
// looked for.
func Reference(ctx context.Context, d Deps, source string) (Result, error) {
	var r Result
	comp, outcome, err := starter.Match(d.Registry, source)
	if err != nil {
		return r, err
	}
	if outcome.Ambiguous != nil {
		if comp, err = d.Choose(ctx, outcome.Ambiguous); err != nil {
			return r, err
		}
	}
	r.Starter = comp
	ref, err := starter.InvokeGuarded(ctx, d.Home, comp, source)
	if err != nil {
		return r, err
	}
	if err := starter.ValidateResponse(ref, comp.Provider.Plugin); err != nil {
		return r, err
	}
	r.Reference = ref
	return r, nil
}

// Locate finds the clone ref names: a path is validated directly and every
// other shape goes through the Locator policy. Only Path, Name and Candidates
// of the Result are set.
func Locate(ctx context.Context, d Deps, ref starter.Reference) (Result, error) {
	var r Result
	if ref.Path != "" {
		normalized, err := reporef.ValidatePath(ref.Path)
		if err != nil {
			return r, err
		}
		r.Path, r.Name = normalized, filepath.Base(normalized)
		return r, nil
	}
	out, err := locator.Resolve(ctx, d.Locator, locator.Reference{
		GitFetchURLs: ref.GitFetchURLs,
		Name:         ref.Name,
		Query:        ref.Query,
	})
	if err != nil {
		return r, err
	}
	if out.Resolved != "" {
		r.Path, r.Name = out.Resolved, filepath.Base(out.Resolved)
		return r, nil
	}
	r.Candidates = out.Candidates
	return r, nil
}

// Retryable reports whether another source could succeed: an invalid or
// unusable path, or a name no Locator found. Everything else is configuration
// or operational and is terminal.
func Retryable(err error) bool {
	switch diag.ExitCode(err) {
	case diag.InvalidPath.Code, diag.UnusableRepo.Code, diag.NoRepositoryFound.Code:
		return true
	}
	return false
}
