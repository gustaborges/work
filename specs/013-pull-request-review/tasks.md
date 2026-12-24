---
description: "Task list for pull request review"
---

# Tasks: Pull Request Review

**Input**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Included, written with the code they cover. Run with `GIT_CONFIG_GLOBAL=/dev/null`.

**Organization**: One phase per slice. US1 is the area, US2 the reviewer, US3 the prune. Phase 7 is in other
repositories.

## Phase 1: Setup (authority)

- [X] T001 Write docs/adr/adr-0042-disposable-review-works.md and docs/adr/adr-0043-reviewers-and-capabilities.md
- [X] T002 Add FR-106–FR-116, use case 7.8, the new concepts and the affected wording to docs/prd.md

## Phase 2: Foundational

**Purpose**: Refactors with no change in behavior, plus the Work model every story needs.

- [X] T003 In internal/work/state.go add `StartModeReview`, `HeadCommit`, schema 6, `Areas` and `WorkSection.Area()`, validating per data-model.md (review requires schema 6, `base_commit`, `head_commit` and the pinned `scm.pull_request` link, forbids slug, convention and archiving); cover round trip, schema 1–5 reads and each rule in internal/work/state_test.go, and update schema expectations in tests/integration/
- [X] T004 Replace folder/status comparisons with the areas of T003 in internal/reconcile/reconcile.go, internal/workcontext/context.go, internal/workcontext/resolve.go, internal/extension/publish.go, internal/create/create.go and internal/workspace/workspace.go; cover a review folder in internal/reconcile/reconcile_test.go and internal/workcontext/context_test.go (depends on T003)
- [X] T005 [P] Split `Resolve` in internal/reporesolve/resolve.go into `Reference` (match, invoke, validate) and `Locate` (path or Locator policy), keeping `Resolve` as their composition for start and backlog
- [X] T006 [P] Move preconditions, bootstrap and first-run setup from internal/cli/start.go to internal/cli/setup_shared.go with no change in behavior; the existing start tests are the check
- [X] T007 [P] Add the exit codes 72–77 of contracts/cli-work-review.md to internal/diag/diag.go and its tests

**Checkpoint**: `make test` passes; only the schema number changed for users.

## Phase 3: User Story 1 - Get a review area from a link (P1)

**Goal**: `work review <link>`, `resume` and `remove` work with no reviewer installed.

**Independent Test**: quickstart steps 1–6, 10, 11 and 13 with a fixture Starter and no reviewer.

- [X] T008 [P] [US1] In internal/starter/starter.go decode `modes.review` into `ReviewMode`, accept `review` in `start_modes`, add `ValidateReview` naming the first missing or invalid field, and let `MergeMode` overlay it, per contracts/starter-review-mode.md; cover in internal/starter/modes_test.go
- [X] T009 [US1] In internal/cli/start.go drop `review` from the offered modes, treating an empty rest as absent; cover in tests/integration/start_modes_test.go (depends on T006, T008)
- [X] T010 [P] [US1] In internal/gitx/gitx.go add a prompt-free context fetch of refspecs, ref deletion and detached worktree creation; cover in internal/gitx/gitx_test.go with a local remote
- [X] T011 [P] [US1] Create internal/review/find.go with the folder name rule of research.md R2, lookup by link and the review lock of R5; cover unsafe names, homonymous repositories, the missing name and a held lock in internal/review/find_test.go (depends on T004)
- [X] T012 [US1] Create internal/review/fetch.go per R3: source selection, private refs, head, target and merge base, refs always deleted; cover matching remote, declared addresses in order, no URLs, missing ref and no common history in internal/review/fetch_test.go (depends on T010)
- [X] T013 [US1] Create internal/review/provision.go per R4: create with full rollback, rebuild that empties the folder but keeps it, its ID and `created_at`, snapshot and index written from one source; cover creation failure at each step, interrupted then repaired rebuild, and data-model.md's rebuild row in internal/review/provision_test.go (depends on T011, T012)
- [X] T014 [US1] Create internal/review/remove.go per R6; cover modified and ignored files, unreachable source clone, symlinked folder, a path outside `reviews/`, a non-review snapshot and an untouched clone in internal/review/remove_test.go (depends on T011)
- [ ] T015 [US1] Exclude reviews from the active list and add a review list in internal/projection/projection.go and internal/worklist/worklist.go, with title and author read from the snapshot; make internal/cli/resume.go and internal/cli/archive.go refuse a named review and point to `work review`; cover in their tests (depends on T004)
- [ ] T016 [US1] Skip discovery for reviews in `RefreshQueries` (internal/extension/refresh.go) and include reviews in internal/cli/refresh.go; let internal/cli/links_live.go take the listed keys as a parameter; cover the pinned link and no discovery in internal/linkrefresh/plan_test.go (depends on T015)
- [ ] T017 [P] [US1] In internal/present/select.go add the alternate action, the Enter label and `SelectAction` per R12, with `Select` unchanged; cover in internal/present/select_test.go, including `r` typed while filtering
- [ ] T018 [US1] Create internal/cli/review.go: the command, its help with no argument, and contract steps 1–3, 5 and 6, ending in the area's folder; register it in internal/cli/root.go (depends on T005, T006, T008, T013)
- [ ] T019 [US1] Create internal/cli/review_resume.go and internal/cli/review_remove.go over one shared list builder; `r` calls the function behind `work review <link>`; removal confirms and moves the terminal out when needed (depends on T014, T016, T017, T018)
- [ ] T020 [P] [US1] Add `start_mode`, `base_branch`, `base_commit` and `head_commit` to the JSON of internal/cli/status.go; cover in internal/cli/status_test.go (depends on T003)
- [ ] T021 [US1] Add tests/fixtures/plugins/review-suite with a review Starter, and tests/integration/review_test.go plus a list test in tests/integration/review_pty_test.go for the independent test, including a fork request, declining, a failed fetch, no new branch in the clone and a Starter without review (depends on T018, T019, T020)

**Checkpoint**: Slice 1 can be merged alone.

## Phase 4: User Story 2 - Open the reviewer with its context ready (P1)

**Goal**: The reviewer's declared items are produced and it opens with the terminal.

**Independent Test**: quickstart steps 1, 7, 8 and 9 with the fixture reviewer.

- [ ] T022 [P] [US2] In internal/plugin/manifest.go add the `reviewer` role, `provides`, `pattern` and `into` with every rule of contracts/reviewer.md, checking items that name an Importer and Importers nothing can run across the whole manifest; cover each refusal in internal/plugin/manifest_test.go
- [ ] T023 [US2] Record the new fields in internal/registry/registry.go and internal/plugininstall/register.go, checking that an older registry still loads; cover in internal/registry/registry_test.go (depends on T022)
- [ ] T024 [P] [US2] Add `Stage.Place(into)` in internal/staging/stage.go per R8; cover nested folders, reserved paths, a collision under `into` and replacement of the Importer's own file in internal/staging/staging_test.go
- [ ] T025 [US2] In internal/extension/import_one.go replace `Automatic` and `Starter` with a `Select` policy callback and apply the destination, so the manifest's `into` also serves internal/extension/importer.go and internal/cli/import.go; existing import tests keep passing, plus one with `into` (depends on T023, T024)
- [ ] T026 [US2] Create internal/extension/provide.go per R9 with a static check of whether an item can be produced; reuse the single-Linker run in internal/extension/linker.go for on-demand discovery; cover order, `pattern`, next candidate on failure, a found link saved, no chaining, disabled plugins and no start subscriptions in internal/extension/provide_test.go (depends on T025)
- [ ] T027 [P] [US2] Create internal/ipc/interactive.go per R11; cover arguments, directory, inherited streams, unchanged environment and exit status in internal/ipc/interactive_test.go
- [ ] T028 [US2] Create internal/cli/reviewer.go: choice with unavailable reviewers and their reasons, `requires` then `optional` with progress and warnings, and the session started under the administrative lock but waited for outside it (depends on T026, T027)
- [ ] T029 [US2] Add contract steps 4, 7 and 8 and arguments after `--` to internal/cli/review.go, holding the review lock to the end and handing over the folder before reporting a failure (depends on T018, T028)
- [ ] T030 [US2] Extend tests/fixtures/plugins/review-suite with reviewers, providers and a Linker, and cover US2's acceptance scenarios in tests/integration/review_test.go and tests/integration/review_pty_test.go, including 75, 76, 77, `work import` and a plugin command while the reviewer is open (depends on T021, T029)
- [ ] T031 [US2] Add references/capabilities.md from contracts/capabilities.md to ai-skills/work-cli-plugin-builder, update its references/component-roles.md, references/plugin-manifest.md and SKILL.md, add a reviewer and a provider to templates/marketplace/plugins/example, add the new types to internal/ipc/contract.go or internal/plugin/contract.go where they apply, then run `go generate ./ai-skills/...`, review the diff and run `make skill-lock` (depends on T008, T022, T026)

**Checkpoint**: The one-command flow works.

## Phase 5: User Story 3 - Prune merged reviews (P3)

**Goal**: `work review prune` deletes the areas of merged pull requests.

**Independent Test**: quickstart step 12.

- [ ] T032 [US3] Create internal/review/prune.go: delete reviews whose saved `scm.pull_request` status is final through `Remove`, skipping a held lock and the current directory, and return what was removed and skipped; cover merged, closed, unchecked, modified, busy and current-directory cases in internal/review/prune_test.go (depends on T014)
- [ ] T033 [US3] Create internal/cli/review_prune.go per R14 and the contract: check statuses with internal/linkrefresh, prune, print removals and skips, and end with 67 when a check failed; register it in internal/cli/review.go; cover merged since the last check, closed, a failed check, nothing to prune and no terminal in tests/integration/review_test.go (depends on T016, T018, T032)

## Phase 6: Polish

- [ ] T034 [P] Add §15 (reviews and reviewers) to docs/add/add-0001-work-system-architecture.md and update its layout, snapshot, role table, Starter modes, staging and command sections
- [ ] T035 [P] Update README.md (commands, snapshot schema 6, `into`) and docs/marketplaces.md (reviewers and capabilities)
- [ ] T036 Run `GIT_CONFIG_GLOBAL=/dev/null make test lint`, vet for Windows and macOS, and record the quickstart.md results

## Phase 7: Companion plugins (other repositories, separate pull requests)

Merge only after the core release that contains Phase 4: a released CLI refuses the new manifest fields.

- [ ] T037 In plugins/github/bin/github-pr-starter.py of work-cli-marketplace offer `review` per contracts/starter-review-mode.md, with the target repository's HTTPS and SSH addresses; cover a fork and a same-repository request in tests/test_github_pr_modes.py
- [ ] T038 In work-cli-marketplace make github-pr-comments-importer and github-pr-description-importer provide their capabilities in the formats of contracts/capabilities.md, moving the fixed folder of plugins/github/bin/_gh.py to `into` in plugins/github/plugin.json, and bump the version; the forked variants declare no `provides`, because a review never has their link
- [ ] T039 In the Prism plugin's repository declare the `reviewer` component and its diffs Importer in plugin.json per contracts/reviewer.md, and read the area from `work status --json`

## Dependencies

- Phase 2 before everything. T003 → T004; T005, T006 and T007 are independent.
- US1: T008, T010, T011 and T017 in parallel; T010 → T012 → T013 → T018 → T019 → T021.
- US2 needs T018 and T021. T022, T024 and T027 in parallel; T022 → T023 → T025 → T026 → T028 → T029 → T030.
- US3 needs only US1. T034–T036 last. T037–T039 after the core release.

## Parallel examples

- US1: T008 (Starter), T010 (Git), T017 (list) touch different packages.
- US2: T022 (manifest), T024 (staging), T027 (process) touch different packages.

## Implementation Strategy

One pull request per slice. The MVP is Phases 2 and 3: an area from a link with nothing to install beyond a
Starter that offers review. Phase 4 completes the one-command flow; Phase 5 can follow at any time after Phase 3.
