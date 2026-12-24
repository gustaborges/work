# Implementation Plan: Re-import Own Files

**Branch**: `feature/reimport-own-files` | **Date**: 2026-12-24 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/012-reimport-own-files/spec.md` (issue #70).

## Summary

Record in the Work snapshot which Importer wrote each file and the hash of what it wrote. Staging
planning then classifies an existing destination as replaceable, unchanged or refused. Applying keeps
the original of each replaced file until the snapshot, now carrying the new record, is saved. That save
is the commit point.

## Technical Context

**Language/Version**: Go 1.26.0, no new dependencies (`crypto/sha256` from the standard library).

**Primary Dependencies**: Existing `staging`, `extension`, `work`, `registry`, `lockfile`, `atomicfile`.

**Storage**: `work-state.json` schema 4 → 5, adding the optional `imports` object.

**Testing**: Go unit and integration tests with the existing fixture plugins; `make test lint`.

**Target Platform**: Linux, macOS, Windows.

**Project Type**: CLI.

**Performance Goals**: None new. Hashing is one extra streaming read of files already being copied or compared.

**Constraints**: All or nothing under the per-Work lock; IPC contract unchanged; schemas 1–4 stay readable.

**Scale/Scope**: Tens to hundreds of imported files per Work.

## Constitution Check

The constitution is still the unratified template, so it gates nothing. The accepted ADRs, PRD and ADD
are the authorities. This feature changes two of them (PRD FR-28 overwrite rule, snapshot schema), so
ADR-0041 records the decision and PRD and ADD are amended (tasks T001–T002). The post-design check is
the same: no new dependency, no IPC change, plugins still never read or write the snapshot.

## Project Structure

### Documentation (this feature)

```text
specs/012-reimport-own-files/
├── spec.md, plan.md, research.md, data-model.md, quickstart.md, tasks.md
└── contracts/cli-work-import.md
```

### Source Code

```text
internal/
  work/state.go                  # schema 5, Imports and ImportRecord
  staging/plan.go                # ownership-aware classification, Modified refusal
  staging/incorporate.go         # replace, restore, discard originals, content hashes
  extension/import_one.go        # owner identity, record commit, Replaced count
  extension/importer.go          # warning for the new refusal reason
  cli/import.go                  # replaced count in the success line
tests/integration/               # end-to-end re-import
docs/prd.md, docs/adr/, docs/add/add-0001-work-system-architecture.md, README.md
```

**Structure Decision**: `staging` stays free of identity and snapshot knowledge: it receives the running
Importer's `path → hash` map and returns the hashes it wrote. `extension` owns identity and persistence.

## Complexity Tracking

No violations.
