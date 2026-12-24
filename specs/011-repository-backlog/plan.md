# Implementation Plan: Repository Backlogs

**Branch**: `feature/backlog` | **Date**: 2026-12-23 | **Spec**: [spec.md](spec.md)
**Input**: Proposal, existing core and adjacent marketplace worktree.

## Summary

Share repository resolution with start, add guarded backlog provider discovery and cursor paging, build an asynchronous two-screen browser using existing shared presentation, persist owner-bound repository personalization, and distribute an optional-runtime GitHub integration. The same services support non-interactive consumers.

## Technical Context

**Language/Version**: Go 1.26.0, sibling marketplace Python 3.  
**Primary Dependencies**: Existing Cobra, Bubble Tea v2, Lip Gloss v2, encoding/json, adminstate/lockfile/atomicfile; optional gh only for GitHub provider execution.  
**Storage**: adminstate-journaled repository_backlogs.json schema 1, missing file empty; no persisted items.  
**Testing**: Go unit/contract/integration, fake subprocess and PTY fixtures, existing platform matrix, sibling Python unittest and authenticated smoke.  
**Target Platform**: Existing Linux/macOS/Windows build and release targets.  
**Project Type**: Local CLI and external executable plugin integration.  
**Performance Goals**: bounded 50-item default/100 max pages, 1 MiB response, 30 s call deadline, responsive navigation while loading, one selected view executed; backpressure on automatic continuation.  
**Constraints**: existing identity, revision guards, terminal theme, pure stored reads, offline bootstrap, no silent upgrade or re-enabling; no MCP implementation.  
**Scale/Scope**: Single user, repository-scoped, multiple enabled providers, live ordered pages.

## Constitution Check

Constitution remains unratified placeholder. Existing accepted ADRs, PRD, ADD and roadmap are authorities. Before and after design, repository identity, guarded invocation, role isolation, offline bootstrap, deterministic publication, existing TUI and test gates are satisfied by proposed design. New role, default builtin set, pure/live read distinction and new CLI grammar require authority amendments before implementation. Task T001 explicitly drafts/reconciles these in PRD → ADR → ADD order, allocating available IDs then obtaining the project's required approval where authority changes; planning does not promote decisions.

## Project Structure

### Documentation

- [Research](research.md), [data model](data-model.md), [CLI](contracts/cli.md), [provider protocol](contracts/provider.md), [TUI](contracts/tui.md), [quickstart](quickstart.md), [tasks](tasks.md).
- Update docs/prd.md, docs/adr (accepted decision amendments/new decision), docs/add/add-0001-work-system-architecture.md, docs/marketplaces.md and README in implementation.

### Source Code

```text
internal/
  reporesolve/              # shared resolver and typed outcomes
  cli/{start,repository_journey,backlog,backlog_picker,repository_backlog,root,help}.go
  gitx/                     # all fetch remotes
  backlog/{discovery,page,schema,views,config,service}.go
  adminstate/               # published state image and lifecycle
  plugin/manifest.go
  ipc/{ipc,contract}.go
  registry/ projection/ plugininstall/ extension/
  present/{async_picker,frame,layout}.go
  diag/diag.go
seed/
  githubissues/             # native provider, Starter, shared gh execution
  marketplace.json
  embed.go
  manifest/
ai-skills/work-cli-plugin-builder/
tests/contract/ tests/integration/
```

Sibling marketplace (separate PR): plugins/github/plugin.json, bin/github-backlog-provider.py, bin/_gh.py (only reusable bounded helpers), tests/test_github_backlog.py and README.md. Core release embeds native package independently; no absolute path or sibling checkout required by build.

**Structure Decision**: Core service depends on repo resolution, registry and IPC; present stays domain-free. CLI adapter connects service and presentation. Persist settings under adminstate; lock only around guarded invocation or short publication. Core owns cursor context, view identity and validation; GitHub owns GitHub query semantics.

## Phase 0 — Research

R1–R8 in research.md resolve repository extraction, TUI reuse, role/IPC, configuration, pagination, distribution, GitHub semantics and command conventions.

## Phase 1 — Design

Data model and contracts define owner-bound state, role fields, request/response, error handling, pagination, CLI and keyboard/visual behavior. Quickstart covers live and automated validation. Existing provider references and all unrelated Work records remain readable.

## Phase 2 — Delivery sequence

1. Authority reconciliation and sibling compatibility handoff.
2. Shared resolution, role/IPC, schema, journal state and guarded service foundations.
3. US1 basic browse/start and included integration.
4. US2 asynchronous pagination/search/retry/error and visual regression.
5. US3 repository personalization and publication.
6. US4 direct reads, second fixture and companion marketplace integration, authoring contract updates.
7. Cross-platform validation, docs, smoke and release review.

## Complexity Tracking

No new framework or external mandatory dependency. New state image is required for repository scope and source continuity; async picker needs generation-tagged state due to external latency. Explicit authority amendments cover default lifecycle and read-only external invocation.
