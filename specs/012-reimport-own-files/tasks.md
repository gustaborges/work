---
description: "Task list for re-importing own files"
---

# Tasks: Re-import Own Files

**Input**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/cli-work-import.md](contracts/cli-work-import.md), [quickstart.md](quickstart.md)

**Tests**: Included, written with the code they cover. Run with `GIT_CONFIG_GLOBAL=/dev/null`.

**Organization**: US1 (refresh) and US2 (protection) are both P1 and ship together: US1 alone would
allow replacements without the guarantees that make them safe.

## Phase 1: Setup (authority)

- [ ] T001 Write docs/adr/adr-0041-importer-owned-file-replacement.md covering research.md R1–R6, following the format of adr-0040
- [ ] T002 Reword FR-28 in docs/prd.md so the only permitted overwrite is an Importer replacing its own unchanged file, reported to the user; update the snapshot example and import rules in docs/add/add-0001-work-system-architecture.md (schema 5, `imports`)

## Phase 2: Foundational

- [ ] T003 [P] In internal/work/state.go add `Imports map[string]ImportRecord` (`imports`, omitempty), raise `Schema` to 5, validate per data-model.md (including no `imports` below schema 5) and update the package comment; cover round trip, schema 1–4 reads and each invalid field in internal/work/state_test.go
- [ ] T004 [P] Update the schema expectations from 4 to 5 in tests/integration/f1_regression_test.go, tests/integration/status_purity_test.go tests/integration/resume_test.go, tests/integration/start_modes_test.go and tests/integration/start_by_plugin_starter_test.go

**Checkpoint**: `go test ./...` passes; behavior is unchanged apart from the schema number.

## Phase 3: User Story 1 - Refresh imported context (P1)

**Goal**: A second run replaces the Importer's unchanged files and adds new ones.

**Independent Test**: quickstart steps 1–3.

- [ ] T005 [US1] In internal/staging/plan.go make `Build` take the running Importer's `rel → sha256` map and classify each staged file as create, replace or unchanged per data-model.md, adding the `Modified` refusal reason; cover in internal/staging/staging_test.go
- [ ] T006 [US1] In internal/staging/incorporate.go replace via a `.work-backup-*` sibling (name reserved with `os.CreateTemp`) plus exclusive create with the original's permission bits, hash the bytes actually written, expose added and replaced counts and the written `rel → sha256`, restore originals on `Rollback` and delete them best effort on `Commit`; cover in internal/staging/incorporate_test.go, including a pre-existing `.work-backup-*` file (depends on T005)
- [ ] T007 [US1] In internal/extension/import_one.go derive the owner (qualified name plus `Provenance.RegistrationID`) from the reloaded registry, pass that owner's records to `Build`, and after the final cancellation check save the updated `imports` with `work.WriteContext` before `Commit`, skipping the write when nothing was added or replaced, and drop entries differing only in letter case from a written path; add `ImportResult.Replaced`; cover in internal/extension/import_one_test.go: second run replaces, identical output is a no-op, a manual run replaces what an automatic run recorded, a file no longer produced keeps its file and entry, a deleted file is recreated and ownership passes to another Importer that writes it, the letter-case rule, another version of the plugin keeps ownership (depends on T003, T006)
- [ ] T008 [US1] In internal/cli/import.go append ` replaced <n>` to the success line when above zero (depends on T007)

**Checkpoint**: Re-import works end to end.

## Phase 4: User Story 2 - Edits and other sources stay protected (P1)

**Goal**: Nothing the user or another source wrote is ever changed, and a failed run changes nothing.

**Independent Test**: quickstart steps 4–6.

- [ ] T009 [US2] Re-check the recorded hash in internal/staging/incorporate.go immediately before each replacement, and cover in internal/staging/refusal_test.go: edited file, unrecorded identical file, path now a directory, one refusal blocking new files, edit between plan and apply (depends on T006)
- [ ] T010 [US2] In internal/extension/import_one.go include the refused path and reason in the manual refusal message; in internal/extension/importer.go add the `Modified` wording to `stagingWarning`; cover in internal/extension/import_one_test.go: other Importer and re-registered marketplace refused; record and files unchanged after refusal, apply failure, snapshot write failure and cancellation (depends on T007, T009)

**Checkpoint**: Both stories hold.

## Phase 5: Polish

- [ ] T011 [P] Add an end-to-end test in tests/integration/reimport_test.go for quickstart steps 1–6 using a fixture Importer, extending tests/fixtures/plugins/ only if its output cannot be varied between runs
- [ ] T012 [P] Update README.md: the `work import` and automatic-import overwrite wording and the "Canonical snapshot" section (schema 5, `imports`)
- [ ] T013 Run `GIT_CONFIG_GLOBAL=/dev/null make test lint` and record the quickstart.md results

## Dependencies

- T001–T002 before code review, not blocking compilation.
- T003 → T007. T005 → T006 → T007 → T008. T006 → T009 → T010. T011–T013 last.
- Parallel: T003 with T005; T011 with T012.

## Implementation Strategy

One pull request. Land phases in order; do not release after Phase 3 without Phase 4.
