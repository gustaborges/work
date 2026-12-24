# Implementation Plan: Link Descriptions and Refresh

**Branch**: `feature/automatic-link-discovery-2` (both repositories) | **Date**: 2026-12-23 | **Spec**: [spec.md](spec.md)
**Input**: PRD FR-26–FR-32, FR-38, FR-84–FR-86; ADD §§7, 9, 11; ADR-0013, ADR-0031, ADR-0037.
**Status**: Planned.

## Summary

Linkers gain a second ability, describing a link, and one batched protocol for discovery and
description. Work saves label, status and check time in the Work snapshot, refreshes on demand
(`work refresh`) and in the background while resume or archive is open, and renders both lists
with one shared row layout. The GitHub plugin adopts the protocol and the neutral
`scm.pull_request` keys, and discovers pull requests only on evidence from the branch's own
commits.

## Technical Context

**Language/Version**: Go 1.26.0 (core); Python 3 standard library (marketplace plugin).
**Primary Dependencies**: Cobra, Bubble Tea v2 (`charm.land/*`); `gh` CLI optional at plugin
runtime. No new or upgraded dependency.
**Storage**: `work-state.json` schema 3 → 4 (additive: `work.base_commit`, `link_details`);
`work.json` gains two optional fields; `work.db` unchanged.
**Testing**: Go unit, subprocess contract (`tests/contract`), PTY and txtar integration
(`tests/integration`) with fixture plugins; Python `unittest` with recorded GitHub answers and
disposable Git repositories. Run Go tests with `GIT_CONFIG_GLOBAL=/dev/null`.
**Target Platform**: Linux, macOS, Windows.
**Project Type**: Single-binary CLI/TUI orchestrating external components.
**Performance Goals**: Lists appear within 100 ms of today's time with 20 Works, because no
plugin or registry work happens before the first frame.
**Constraints**: At most 4 plugin processes, 20 items per run; no daemon; no core timeout
(ADD), background runs end when the list closes; no forge knowledge in the core.
**Scale/Scope**: Tens of active Works, a handful of Linkers.

## Constitution Check

The constitution is the unfilled template and adopts no principles. PRD and ADRs govern.

| Gate | Evidence (before research and after design) |
| --- | --- |
| No integration in the core (PRD §4) | Core handles keys, labels and tones only; all GitHub logic is in the plugin. |
| Process trust and typed output (ADR-0000/0006/0012) | External processes, declared inputs only, validated replies. |
| Data namespaces (ADR-0013/0024) | Public `scm.*` keys; provider binding unchanged; details keyed by stored key. |
| Snapshot authority (NFR-5) | Details live in the snapshot; `work.db` needs no new data. |
| Determinism (NFR-3/9) | Static eligibility (key, pattern, subscription, inputs); ties broken by qualified name. |
| Automatic context rules (ADR-0031) | Known links are never rediscovered; decisions fixed before a run. |

Result: PASS. New decision to record: ADR-0039 (link descriptions, batched refresh, lock use).

## Project Structure

### Documentation (this feature)

```text
specs/011-link-descriptions/
├── spec.md, plan.md, research.md, data-model.md, quickstart.md, tasks.md
├── checklists/requirements.md
└── contracts/
    ├── linker-protocol.md        # batch wire format, manifest, eligibility
    ├── semantic-conventions.md   # version 1.1: scm.* keys, base_commit fact
    ├── cli.md                    # work refresh, targets, status, settings
    ├── screens.md                # shared row layout
    └── github-pr-linker.md       # evidence rule and states
```

### Source Code

```text
# repo_work
internal/work/state.go            # schema 4: base_commit, link_details
internal/create/create.go         # record base_commit
internal/semconv/                 # base_commit fact
internal/plugin/manifest.go       # describe, refresh:requested
internal/plugininstall/register.go, internal/registry/registry.go  # carry describe
internal/ipc/ipc.go, contract.go  # batch linker request/response
internal/linkrefresh/             # NEW: plan, batch, run, commit
internal/extension/linker.go      # start discovery as a batch of one
internal/extension/publish.go     # manual link clears details
internal/adminstate/invocation.go # one lock around a set of runs
internal/config/config.go         # list_links, link_freshness
internal/diag/diag.go             # refresh-failed (67)
internal/present/                 # shared work row, live updates
internal/cli/                     # refresh.go (new), targets.go (new), resume, archive, status
tests/fixtures/plugins/, tests/contract/, tests/integration/
ai-skills/work-cli-plugin-builder/
README.md, docs/prd.md, docs/add/, docs/adr/adr-0039-*.md

# repo_work-cli-marketplace
plugins/github/plugin.json, plugins/github/bin/, tests/, README.md
```

**Structure Decision**: One new package, `internal/linkrefresh`, so refresh is not tangled with
the start-time pipeline in `internal/extension`; both share the batch types in `internal/ipc`.

## Delivery order

1. Core contracts and storage (protocol, manifest, schema 4).
2. `work refresh` and `status` (Story 1, the MVP).
3. Screens and background refresh (Story 2).
4. Path targets (Story 3).
5. GitHub plugin (Story 4); it can start once step 1 is fixed.

## Complexity Tracking

| Choice | Why needed | Simpler alternative rejected because |
|---|---|---|
| Administration lock held once around parallel runs, with commits under Work locks meanwhile | Parallel runs plus saving finished batches | Per-run locking serializes; committing after release loses finished work on cancel. Safe because nothing takes a Work lock and then the administration lock (research R6). |
| New `work.base_commit` | Reliable "commits of its own" | Comparing with the current base loses merged pull requests. |
