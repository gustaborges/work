# Tasks: Link Descriptions and Refresh

**Input**: `specs/011-link-descriptions/` (spec, plan, research, data-model, contracts, quickstart)

**Repositories**: paths are relative to the `repo_work` worktree. `MKT/` means
`../../repo_work-cli-marketplace_feature-automatic-link-discovery-2/worktree/`.

**Tests**: included; every story's success criteria need automated evidence. Run Go tests with
`GIT_CONFIG_GLOBAL=/dev/null`.

**Format**: `[ID] [P?] [Story] Description`. `[P]` = different files, no unfinished dependency.

## Phase 1: Setup

- [X] T001 Confirm the baseline in both repositories before changing anything: `GIT_CONFIG_GLOBAL=/dev/null make test` and `make lint` here, `python3 -m unittest discover -s tests` in `MKT/`; record any pre-existing failure in specs/011-link-descriptions/validation.md

## Phase 2: Foundational (blocks all stories)

- [X] T002 Schema 4 in internal/work/state.go: optional `work.base_commit`, optional `link_details` map (`label`, `status{text,tone,final}`, `checked_at`, `pinned`) per data-model.md; read 1–4, write 4; validate limits and tones; add `SetLink(key, value, pinned)` that drops that key's other details; tests in internal/work/state_test.go and update schema-3 expectations elsewhere
- [X] T003 Record the full base object ID in `work.base_commit` in internal/create/create.go (all three start modes), with a test per mode in internal/create/create_test.go (depends on T002)
- [X] T004 [P] Add the `base_commit` fact to `Facts` in internal/semconv/semconv.go and to `fact()` in internal/extension/eligible.go (absent when empty); tests beside each
- [X] T005 [P] Manifest per contracts/linker-protocol.md in internal/plugin/manifest.go: `describe {pattern?, inputs?}` (RE2 compiled at validation, unknown fields rejected), event `refresh:requested` valid only in `discover.on`, Linker needs `discover`, `describe` or `manual`; update internal/plugin/contract.go; tests in internal/plugin/manifest_test.go and tests/contract/manifest_coverage_test.go
- [X] T006 Carry `describe` (and its inputs, separate from `discover.inputs`) through internal/registry/registry.go and `ComponentEntry` in internal/plugininstall/register.go, with tests (depends on T005)
- [X] T007 [P] Replace `LinkerInput`/`LinkerResponse`/`InvokeLinker` in internal/ipc/ipc.go with the batch types: invalid-response rules for the whole run, per-item validation returned as item errors, `may_replace` items may answer with a different `value`; list the new types in internal/ipc/contract.go; table tests in internal/ipc/ipc_test.go
- [X] T008 Send `start:finalized` discovery as a batch of one in internal/extension/linker.go; save `label`, `status`, `checked_at` with the link through `PublishLink`; `PublishLink` in internal/extension/publish.go uses `SetLink`, pinned only for manual `work link`; tests in internal/extension/run_linker_test.go and publish_test.go (depends on T002, T007)
- [X] T009 Move every Go Linker fixture to the batch protocol: tests/fixtures/plugins/{context-suite,manual-suite,restricted-suite}/main.go, internal/starter/testdata/publisher/main.go, internal/extension test harness, and any Linker under examples/marketplaces/; run tests/contract/extension_protocol_test.go and fix expectations (depends on T007)
- [X] T010 [P] Add `list_links` (public keys; absent → `["scm.pull_request"]`, empty → none) and `link_freshness` (duration ≥ 0, default 10m) to internal/config/config.go with accessors and tests in internal/config/
- [X] T011 [P] Add category `refresh-failed` (67) to internal/diag/diag.go and `All`, update internal/diag/diag_test.go

**Checkpoint**: existing journeys pass on the new protocol and state shape.

## Phase 3: User Story 1 - `work refresh` (P1) 🎯 MVP

**Goal**: find and describe links on demand and save them.
**Independent test**: with two Works and a fixture Linker, `work refresh` then `work status`.

- [X] T012 [P] [US1] Create fixture plugin tests/fixtures/plugins/refresh-suite/ (plugin.json + main.go): two Linkers for `scm.pull_request` with `describe` and `refresh:requested`, driven by a script file so tests choose finds, statuses, item errors, delays, and a log of each run's items
- [X] T013 [US1] Create internal/linkrefresh/plan.go: from Works, registry and config build per-Linker batches (≤20 items) by the eligibility rules in contracts/linker-protocol.md, resolving discovery and describe inputs before anything runs and setting `may_replace` on unpinned links, with `forced` (all keys, ignore freshness and final) and `due` (only `list_links`, older than freshness, not final) modes; table tests in plan_test.go
- [X] T014 [US1] Add `WithInvocations` to internal/adminstate/invocation.go (research R6) with a configurable lock wait; test that committing under a Work lock inside it succeeds and that a concurrent `PublishLink` cannot deadlock
- [X] T015 [US1] Create internal/linkrefresh/run.go: run batches with at most 4 processes, merge answers per (Work, key) by qualified name with a warning on conflicting finds, emit one result per item as soon as all its Linkers finished; cancellation kills processes and keeps committed results; tests in run_test.go
- [X] T016 [US1] Create internal/linkrefresh/commit.go: under the Work lock re-read the snapshot, apply the data-model.md transitions (including replacement) only if the link is unchanged and the Work still active, record `discover` provenance, never call Importers; return `new`/`was <status>`/`was <label> <status>`/failed per item; tests in commit_test.go including concurrent `work link` and archive (depends on T002)
- [X] T017 [US1] Create internal/cli/refresh.go: `work refresh [WORK]...` (IDs here; paths in US3), all targets validated first, `--json` rejected, output, summary, warnings and exit codes exactly per contracts/cli.md; register it in internal/cli/root.go with its help group; update internal/cli/help_test.go and tests/integration/help_inventory.txtar (depends on T011, T013–T016)
- [X] T018 [P] [US1] Show `link-status` lines and `link_details` JSON in internal/cli/status.go per contracts/cli.md, with internal/cli/status_test.go and tests/integration/status.txtar
- [X] T019 [US1] Integration test tests/integration/refresh.txtar: new, changed, replaced, pinned link kept, unchanged, item error (kept, exit 67), no Linker, damaged snapshot skipped, 21 Works → two runs, 12 Works → one run, no Importer run (depends on T012, T017)

**Checkpoint**: Story 1 works alone.

## Phase 4: User Story 2 - resume and archive (P2)

**Goal**: one shared row with the link column, refreshed in the background.
**Independent test**: with saved details and a slow fixture Linker, open each list.

- [X] T020 [US2] Create internal/present/workrow.go: the shared renderer of contracts/screens.md (two lines, blank separator, 22-cell column at `min(width,88)-22`, narrow layout, tone colors on the status word only, padding and truncation), domain-free; golden tests in workrow_test.go at widths 100, 88, 70, 64 and 40, with and without color
- [X] T021 [US2] Use it from internal/present/select.go via new optional fields on `Option` (column label/status/tone, spacing), keeping every other selector unchanged; fix `rows()` for the 3-line rows; tests in select_test.go and tests/integration/selector_geometry_test.go
- [X] T022 [US2] Use it from internal/present/picker_view.go for archive rows via new optional `PickerItem` fields, warning in the right column on line 2; adjust internal/present/picker_test.go (depends on T020)
- [X] T023 [US2] Add a row-update channel to `SelectSpec` and `PickerSpec`, forwarded with `tea.Program.Send` (internal/present/wizard.go, select.go, picker.go); updates change the cell and filter text without moving the cursor to another Work; unit tests (depends on T021, T022)
- [X] T024 [P] [US2] In internal/worklist/worklist.go attach to each row the first `list_links` link and its details, read from the snapshot; tests in worklist_test.go
- [X] T025 [US2] Create internal/cli/links_live.go: start a `due` refresh in a goroutine when a list opens (nothing before the first frame), 1 s lock wait, silent failures (details only under `WORK_DEBUG`), `…` for never-checked rows, translate results to row updates, and a `stop()` that cancels and waits (depends on T015, T016, T023)
- [X] T026 [US2] Wire internal/cli/resume.go: column, live updates, filter text, `stop()` before the Work is resumed (depends on T024, T025)
- [X] T027 [US2] Wire internal/cli/archive_picker.go and archive.go: `DisplayName` titles and time•branch line, dirty-first order, drop the "Opened …" preview and the path detail line, column, live updates, `stop()` before the dirty re-read and archiving; `work archive <targets>` review starts no refresh (depends on T024, T025)
- [X] T028 [US2] PTY tests in tests/integration/link_lists_pty_test.go: first frame before a delayed Linker answers, in-place update, no run within freshness or when final, quit mid-run exits promptly with nothing printed over the screen, filter `merged`, same column on both screens (depends on T026, T027)
- [X] T029 [US2] Add a 20-Work case to tests/integration/performance_test.go asserting SC-001

**Checkpoint**: Stories 1 and 2 work.

## Phase 5: User Story 4 - GitHub plugin (P2)

**Goal**: real labels and statuses, never an unrelated pull request.
**Independent test**: recorded GitHub answers plus disposable Git repositories.
Needs only Phase 2 (protocol fixed), so it can run alongside Phases 3 and 4.

- [X] T030 [P] [US4] Write MKT/tests/test_github_pr_linker.py first: every row of the case table in contracts/github-pr-linker.md, plus states, replacement, item errors, several items in one request, and the REST fallback
- [X] T031 [US4] In MKT/plugins/github/bin/_gh.py add batch stdin/stdout helpers, push-remote and start-point resolution, own-commit listing, the aliased GraphQL query and REST fallback
- [X] T032 [US4] Rewrite MKT/plugins/github/bin/github-pr-linker.py for discovery and description per contracts/github-pr-linker.md (depends on T030, T031)
- [X] T033 [P] [US4] Move MKT/plugins/github/bin/github-issue-linker.py to the batch protocol, input `scm.pull_request`, same evidence order
- [X] T034 [P] [US4] Publish `scm.pull_request`, `scm.forked_pull_request`, `scm.pull_request.number` in MKT/plugins/github/bin/github-pr-starter.py and consume the new keys in the six `github-*pr-*-importer.py` scripts
- [X] T035 [US4] Update MKT/plugins/github/plugin.json (version 2.0.0, PR Linker manifest from contracts/linker-protocol.md, issue Linker input, importer inputs), MKT/tests/test_github_pr_modes.py and MKT/README.md (depends on T032–T034)

## Phase 6: User Story 3 - paths as targets (P3)

**Goal**: `.` or any path inside a Work names it.
**Independent test**: run each command with `.` from inside a Work.

- [X] T036 [US3] Create internal/cli/targets.go: ID first, then `workcontext.Current(path)`, with the four distinct errors of contracts/cli.md; tests in internal/cli/targets_test.go (files, directories, symlinks, source clone, archived)
- [X] T037 [US3] Use it in internal/cli/refresh.go (validate all, then run) (depends on T017, T036)
- [X] T038 [US3] Use it in internal/cli/status.go, resume.go and archive.go keeping each command's existing outcomes for bad targets; update usage strings and tests/integration/archive_current_dir.txtar, resume_by_id.txtar, status.txtar (depends on T036)

## Phase 7: Polish and cross-cutting

- [X] T039 [P] Write docs/adr/adr-0039-link-descriptions-and-batched-refresh.md; add FR-92 onward (from spec.md) to docs/prd.md; update ADD §§7 and 9 in docs/add/add-0001-work-system-architecture.md
- [X] T040 [P] Update README.md: `work refresh`, path targets, the list column, `list_links`/`link_freshness`, Linker authoring
- [X] T041 Update ai-skills/work-cli-plugin-builder/references/*.md and templates/ for the batch protocol, `describe`, `refresh:requested`, `scm.*` keys and `base_commit`; run `go generate ./ai-skills/...`, review the diff, then `make skill-lock` (AGENTS.md rule)
- [X] T042 Run specs/011-link-descriptions/quickstart.md under a temporary HOME, then `make test`, `make lint` and the MKT tests; record results, including native Windows/macOS as pending CI, in specs/011-link-descriptions/validation.md

## Phase 8: Open links and `work link` wording

- [X] T043 Add internal/browser and the `o` key to both lists (internal/present, internal/cli), with tests (FR-029)
- [X] T044 Reword `work link` in internal/cli/link.go and context_shared.go, update its tests, and MKT manual descriptions (github 2.0.1) (FR-030)

## Dependencies

```text
Setup → Foundational → US1 → US2
                    ↘ US4 (parallel)
                 US1 → US3
all stories → Polish
```

## Parallel opportunities

- Phase 2: T004, T005, T007, T010, T011 (and T002 alongside them).
- US1: T012 with T013/T014; T018 once T002 is done.
- US2: T024 alongside T020–T023.
- US4: T030, T033, T034; the whole phase against US1/US2.

## Implementation strategy

1. **MVP**: Phases 1–3. `work refresh` and `status` work with any conforming Linker.
2. Add Phase 5, giving real GitHub data through the explicit command.
3. Add Phase 4, the screens you asked for.
4. Add Phase 6, then Polish.
