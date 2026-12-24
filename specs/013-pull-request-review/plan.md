# Implementation Plan: Pull Request Review

**Branch**: `feature/review` | **Date**: 2026-12-24 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/013-pull-request-review/spec.md` and the review proposal.

## Summary

Add `work review`: a disposable Work in `reviews/`, described by a new `review` Starter mode, fetched from
the target repository and checked out detached. A new `reviewer` role declares the context it needs as
capabilities; Importers declare what they provide and where it goes. Work imports only that, then hands
the terminal to the reviewer. `work review prune` deletes the merged ones.

## Technical Context

**Language/Version**: Go 1.26.0, no new dependencies.

**Primary Dependencies**: Existing `reporesolve`, `starter`, `extension`, `staging`, `linkrefresh`, `present`, `gitx`, `adminstate`, `lockfile`.

**Storage**: `work-state.json` schema 5 → 6 (`start_mode: "review"`, `head_commit`). The index and `registry.json` keep their schema versions; the registry gains optional component fields.

**Testing**: Go unit, contract and integration tests with fixture plugins and local Git remotes; `make test lint`.

**Target Platform**: Linux, macOS, Windows.

**Project Type**: CLI.

**Performance Goals**: The review list opens from saved data, without waiting for network or plugins (SC-006).

**Constraints**: No forge knowledge in the core. Every remote step precedes any deletion. No administrative or per-Work lock is held while a reviewer runs. Existing Works stay readable; `work start`, `work import` and `work refresh` keep their behavior.

**Scale/Scope**: Tens of review areas; a handful of items per reviewer.

## Constitution Check

The constitution is still the unratified template, so it gates nothing. The accepted ADRs, PRD and ADD are
the authorities. This feature changes the snapshot, the component model and the command surface:
[ADR-0042](../../docs/adr/adr-0042-disposable-review-works.md),
[ADR-0043](../../docs/adr/adr-0043-reviewers-and-capabilities.md) and PRD FR-106–FR-116 are written with this
plan; the ADD follows in the tasks. Post-design check: no new dependency, plugins still never read or write
the snapshot, and the core still names no forge.

## Project Structure

### Documentation (this feature)

```text
specs/013-pull-request-review/
├── spec.md, plan.md, research.md, data-model.md, quickstart.md, tasks.md
└── contracts/
    ├── cli-work-review.md     # commands, output, exit codes
    ├── starter-review-mode.md # modes.review
    ├── reviewer.md            # manifest fields, item resolution, execution
    └── capabilities.md        # file names and formats
```

### Source Code

```text
internal/
  work/state.go              # schema 6, StartModeReview, Areas, Area()
  review/                    # NEW: find, lock, fetch, provision, remove, prune
  starter/                   # modes.review decoding and validation
  reporesolve/               # split into Reference + Locate; Resolve composes them
  gitx/                      # fetch into private refs, detached worktree
  plugin/, registry/         # reviewer role; provides, pattern, into, requires, optional
  extension/provide.go       # NEW: capability resolution and on-demand Linkers
  extension/import_one.go    # selection policy as a callback; placement via into
  staging/stage.go           # place output under a destination folder
  ipc/interactive.go         # NEW: run a component with the user's terminal
  present/select.go          # optional second action on a row
  worklist/, projection/, reconcile/, workcontext/, linkrefresh/  # areas, review rows
  cli/review.go, review_resume.go, review_remove.go, review_prune.go, reviewer.go  # NEW
  cli/setup_shared.go        # NEW: preconditions and first-run setup shared with start
  cli/status.go, refresh.go, resume.go, archive.go, links_live.go
ai-skills/work-cli-plugin-builder/   # roles, manifest, capabilities, generated references
docs/add/, docs/marketplaces.md, README.md
```

**Structure Decision**: `review` owns the area's life and knows nothing about plugins or terminals.
`extension` owns which component runs and what it receives, and knows nothing about reviews beyond the
items it is given. `cli` composes the two, as it does for `create` and `extension` in `work start`. `create`
is not extended: it is built around branches, and a rebuild has different rollback rules.

## Delivery

One pull request per slice, each usable alone: (1) the area, (2) the reviewer, (3) prune.
The marketplace changes follow in their own repository, after the core release they need.

## Complexity Tracking

No violations.
