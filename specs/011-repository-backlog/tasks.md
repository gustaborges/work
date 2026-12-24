# Tasks: Repository Backlogs

**Input**: [spec.md](spec.md), [plan.md](plan.md), [research.md](research.md), [data-model.md](data-model.md), [contracts](contracts/), [quickstart.md](quickstart.md).

All tasks are implementation-phase work. Paths are relative to the core root unless explicitly marked sibling marketplace. Tests are required by FR-021. [P] marks independently editable tasks after their listed prerequisites.

## Phase 1: Setup

- [X] T001 Reconcile and draft authority changes in docs/prd.md, docs/adr/ and docs/add/add-0001-work-system-architecture.md for repository-only journey, role/IPC, direct grammar, pure versus live reads, new builtin default lifecycle and shared TUI; establish accepted authority before implementation.
- [X] T002 Record baseline core and sibling revisions, available diagnostic codes and role switch sites in specs/011-repository-backlog/validation.md; coordinate companion marketplace changes using ../../repo_work-cli-marketplace_feature-backlog/worktree without making core build depend on it.
- [ ] T003 [P] Prepare fixture marketplace with two independently named providers, colliding display names, matching Starter, fake gh and deterministic delayed/failure cases in tests/fixtures/backlog/; document runnable fixture setup in specs/011-repository-backlog/quickstart.md.

## Phase 2: Foundational

- [X] T004 [P] Add resolution regression cases for paths, repo names, raw endpoints, Starter collision and locator ambiguity in internal/cli/start_test.go and tests/integration/backlog_resolution_test.go (FR-001).
- [X] T005 [P] Add manifest acceptance/forbidden-field and strict bounded IPC fixtures in internal/plugin/manifest_test.go, internal/ipc/ipc_test.go and tests/contract/manifest_coverage_test.go (FR-020).
- [X] T006 [P] Add schema/defaults and view identity/config overlay tests in internal/backlog/schema_test.go and internal/backlog/views_test.go (FR-004, FR-015–017).
- [X] T007 [P] Add state image, missing-state pure read, concurrent-write and recovery tests in internal/adminstate/backlog_test.go and tests/integration/backlog_config_test.go (FR-017–019).
- [X] T008 Extract typed repository resolution in internal/reporesolve/resolve.go, preserve guards, Starter provenance, locator policy/ambiguity and retry errors; update internal/cli/start.go and repository_journey.go to share steps while keeping creation-only choices in start (T004).
- [X] T009 Extend internal/gitx remote helpers and generic seed/starter/main.go fallback to recognize endpoints and gather sanitized ordered fetch URLs, including raw origin identity digest using internal/repoidentity (T008).
- [X] T010 Add RoleBacklogProvider and exact role rules in internal/plugin/manifest.go; audit registry, projection, plugininstall and administration switch sites, preserve enabled-only dispatch (T005).
- [X] T011 Implement typed discover/list IPC, strict response validation, bounded execution and reflected descriptor types in internal/ipc/ipc.go and internal/ipc/contract.go; add diagnostics in internal/diag/diag.go (T010).
- [X] T012 Implement generic schema subset, defaults, validation and effective owner-bound view resolution in internal/backlog/schema.go and views.go (T006).
- [X] T013 Extend internal/adminstate snapshot/imageNames/modelBytes/statePath, recovery allowlist and journal publication with repository_backlogs.json, missing-state behavior and record compare-and-update (T007).
- [X] T014 Implement discovery and scoped provider invocation in internal/backlog/discovery.go and service.go; deterministic provider order, all statuses, schemas, applicable results, no eager list, revision/source guards, sanitized projection (T009–T013).
- [X] T015 Implement first bounded page retrieval and query-bound cursor envelope in internal/backlog/page.go; validate limit, identity, URL, response size, opaque cursor and revision (T011,T014).
- [X] T016 Implement preferred/last-used resolution and short transactional remembered-selection patch in internal/backlog/config.go (T012–T014).

**Checkpoint**: Shared resolver regression, role parser, invocation, state journal and service foundation pass before public browsing.

## Phase 3: User Story 1 — Find and start repository work (P1)

**Independent test**: Resolve fixture clone, choose view and item, enter exact existing start URL journey; cancel or confirm normally; builtin GitHub available on fresh authenticated setup.

- [X] T017 [P] [US1] Add first-view fallback, starter handoff, root help, cancellation and non-TTY tests in tests/integration/backlog_pty_test.go and internal/cli/backlog_test.go (FR-001–008).
- [X] T018 [P] [US1] Add fake-gh provider/Starter and default-set lifecycle tests in seed/githubissues/provider_test.go, seed/githubissues/starter_test.go, internal/bootstrap/bootstrap_test.go and tests/integration/marketplace_bootstrap_test.go (FR-013–014).
- [X] T019 [US1] Implement generic single-choice async browser screen foundation in internal/present/async_picker.go using frame/layout/geometry/session/theme shared helpers, grouped provider headings and item/view switching per contracts/tui.md.
- [X] T020 [US1] Implement adapter and daily backlog command in internal/cli/backlog.go and internal/cli/backlog_picker.go, user-facing no-views/errors, root-only setup as needed, current repo and missing source behavior, remember choice, recheck revision before exiting terminal and invoke runStart with exact URL (T019).
- [X] T021 [US1] Register daily command and grouped help in internal/cli/root.go, internal/cli/help.go and tests/integration/help_inventory.txtar; keep static home unchanged.
- [X] T022 [US1] Implement native gh helper and GitHub applicability/config discovery with three builtins in seed/githubissues/provider.go and seed/githubissues/gh.go; auth/runtime/network failures actionable, deterministic repository selection and explicit mapping.
- [X] T023 [US1] Implement bounded native issue listing and native issue Starter in seed/githubissues/page.go and seed/githubissues/starter.go, scoped query, auth and verified issue URL, existing github.issue key; normal collision behavior with sibling integration.
- [X] T024 [US1] Add native entrypoints, manifest, catalog and embedded seed build across supported platforms in seed/githubissues/cmd/, seed/manifest/, seed/marketplace.json, seed/embed.go, Makefile and release workflows (T022–T023).
- [X] T025 [US1] Extend default-set bootstrap and durable explicit removal intent in internal/bootstrap/bootstrap.go, internal/adminstate/lifecycle.go and internal/pluginadmin/install.go and uninstall.go; journal both defaults on fresh initialization, preserve existing homes, policy and no offline dependency (T024).
- [X] T026 [US1] Verify US1 against fixture and native fake-gh with T017–T018; run start collision, offline and bootstrap regression tests, record in specs/011-repository-backlog/validation.md.

## Phase 4: User Story 2 — Browse large or partially available backlogs (P1)

**Independent test**: 3+ bounded pages, duplicate IDs, remote/local search, stale response, empty and retry while navigating with shared presentation.

- [X] T027 [P] [US2] Add deterministic pagination/search generation, cursor cycle, empty page, network/transport failure, cancellation and stale revision tests in internal/backlog/page_test.go and internal/backlog/discovery_test.go.
- [ ] T028 [P] [US2] Add shared layout/profile tests in internal/present/async_picker_test.go and internal/present/layout_test.go for Primary/Muted/Text/Focus weights and color, wrapping complete hints, narrow/short/wide height, Unicode, mono/no color and resize.
- [X] T029 [US2] Implement chain state, bounded continuation, query digest/revision check, cursor history, deduplication, no-progress behavior and retry in internal/backlog/page.go (T027).
- [X] T030 [US2] Add generation-tagged async loading and cancellation, focus-by-ID, local search and remote debounce, PageDown/End and near-end prefetch, explicit retry and progress in internal/present/async_picker.go and internal/cli/backlog_picker.go (T029).
- [X] T031 [US2] Finish hierarchy/layout per contracts/tui.md using internal/present/frame.go/layout.go helpers; ensure keyboard search state, Tab/Esc restoration, loading/empty/error hint accuracy, no new palette or direct domain imports (T028–T030).
- [X] T032 [US2] Complete multi-provider partial discovery diagnostic rendering and retry in internal/cli/backlog.go and internal/cli/backlog_picker.go; no-view reasons absent/inapplicable/hidden/failed.
- [ ] T033 [US2] Extend tests/integration/backlog_pty_test.go for delayed results/navigation, resize, local empty load more, retry, view switching, terminal restoration and no Work on Esc/Ctrl+C, run T027–T028 and record visual parity in specs/011-repository-backlog/validation.md.

## Phase 5: User Story 3 — Personalize repository views (P2)

**Independent test**: Configure a repository, observe effective views across clones, disable/re-register provider without rebinding, reset and test conflicting writes.

- [X] T034 [P] [US3] Add end-to-end mutation tests for provider set, custom add/remove, override, hide/show, order, prefer and reset in tests/integration/backlog_config_test.go; invalid schema, owner changes, reset and preference races.
- [X] T035 [US3] Implement repository provider settings, preset overrides, custom definitions, hide/order, preference and reset mutations in internal/backlog/config.go; validate current schema and affected snapshot at publication, preserve dormant refs and unrelated records.
- [X] T036 [US3] Implement direct repository backlog config/mutation commands in internal/cli/repository_backlog.go and internal/cli/repository.go according to contracts/cli.md, pure config show, JSON input validation, actionable diagnostics and reset confirmation.
- [X] T037 [US3] Wire current effective views and stored last-used/preferred into discovery and picker in internal/backlog/views.go and internal/cli/backlog.go; new defaults append, unavailable choices fall back, preferred update selects next opening.
- [X] T038 [US3] Verify T034 and adminstate fault/recovery tests, no persistent writes on pure settings read in tests/integration/admin_purity_test.go; record outcomes in specs/011-repository-backlog/validation.md.

## Phase 6: User Story 4 — Integrate a provider and consume views programmatically (P2)

**Independent test**: Install a distinct fixture and sibling GitHub integration; discover/list through direct JSON, show partial failures and verify no durable domain writes.

- [X] T039 [P] [US4] Add contract and direct read tests for identity, limit, cursor, statuses, unavailable runtime, malformed output, no bootstrap/ANSI, no preference writes and config inspection in tests/contract/backlog_provider_test.go and tests/integration/backlog_read_test.go.
- [X] T040 [US4] Implement provider list/view list/item list and machine-readable projection in internal/cli/repository_backlog.go; read-only repository resolution, guarded live reads, cursor and search capability checks, stable exit/streams (T039).
- [X] T041 [P] [US4] In sibling marketplace ../../repo_work-cli-marketplace_feature-backlog/worktree/plugins/github/bin/github-backlog-provider.py implement same bounded discover/list contract using _gh.py helpers as appropriate; test fake gh in sibling tests/test_github_backlog.py, register role in sibling plugins/github/plugin.json, bump package version and document in sibling README.md. Coordinate separate marketplace PR, no core build dependency.
- [ ] T042 [US4] Demonstrate both fixture and sibling provider, separate registered identities, issue Starter collision and source lifecycle in tests/integration/backlog_provider_test.go (T040–T041).
- [X] T043 [US4] Update ai-skills/work-cli-plugin-builder/SKILL.md, references/component-roles.md, plugin-manifest.md, validate-and-publish.md and new backlog protocol reference; add example provider/scaffold under templates/marketplace/plugins/example including manifest and bin/backlog.py; align prose with actual parser, bounded IPC and lifecycle.
- [X] T044 [US4] Extend ai-skills/fixtures_test.go, ai-skills/contract_test.go and ai-skills/drift_test.go for role/IPC/schema examples and actual invocation routes, including behavior not represented by descriptors (T043).
- [X] T045 [US4] Run go generate ./ai-skills/...; inspect all generated differences and prose/templates/fixtures; explicitly run make skill-lock and verify non-mutating CI in ai-skills/ and Makefile (T044).
- [X] T046 [US4] Verify direct commands, JSON/streams, multiple providers, failure isolation and authoring fixtures; record results in specs/011-repository-backlog/validation.md.

## Phase 7: Polish & Cross-Cutting Concerns

- [X] T047 [P] Update README.md, docs/marketplaces.md and docs/add/add-0001-work-system-architecture.md with implemented behavior, authority links, discovery/config examples, runtime requirements and existing-install opt-in.
- [X] T048 Run make seed, go test ./..., make lint, host build and existing three-platform seed-all/release CI checks; verify generated content and pin stay unchanged during CI. Record in specs/011-repository-backlog/validation.md.
- [ ] T049 Run authenticated GitHub smoke per quickstart, with temporary Work home and disposable test repo, verify open/assigned/unassigned, pagination, query config, missing/auth/network diagnostics and URL handoff; record actual evidence in specs/011-repository-backlog/validation.md.
- [X] T050 Review implementation against FR-001–022, SC-001–007, ADR-0021/0037/0038 visual contract, old Work/start behavior, sibling compatibility and mandatory skill-lock review. Record outstanding failures in specs/011-repository-backlog/validation.md and fix before delivery.

## Dependencies & Execution Order

Setup → foundations → US1 → US2 → US3 → US4 → polish. US1 and US2 form initial usable MVP (fixture and included GitHub; bounded paging/search and recovery). US3 builds on shared effective-view and state foundations. US4 read path depends on discovery/page service and uses US3 command group; sibling implementation can proceed after T011 contract stability. Tests precede corresponding implementation and are independently runnable.

### Parallel examples

- Foundation: T004–T007 touch separate test packages after T003; T008–T009 preserve start and Git resolution before wiring.
- US1: T017 and T018 can be authored concurrently after foundations; native provider and UI paths may proceed independently before packaging.
- US2: T027 and T028 can be concurrent; T029 precedes T030.
- US3: T034 precedes T035–T037.
- US4: T039 and sibling T041 can proceed independently; T043–T045 sequentially update authoring assets and pin.

## Implementation Strategy

Start with authority and shared foundations; demonstrate fixture-backed daily start before enabling GitHub default distribution. Complete async and visual validation before declaring MVP. Add personalization and programmatic operations, then validate companion provider, authoring contract and real GitHub smoke.

## Coverage

| Requirements | Tasks |
|---|---|
| FR-001,006 | T004,T008–009,T017,T020,T026 |
| FR-002–005 | T010–016,T019–020,T032,T037 |
| FR-007–008 | T019–021,T028,T030–033 |
| FR-009–012 | T015,T027–030,T033 |
| FR-013–014 | T018,T022–026,T049 |
| FR-015–017 | T006–007,T012–013,T034–038 |
| FR-018–020 | T005,T010–011,T014–015,T036,T039–042 |
| FR-021–022 | T001–003,T026,T033,T038,T042–050 |
