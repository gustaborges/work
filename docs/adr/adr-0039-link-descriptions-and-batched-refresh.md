# ADR-0039: Link descriptions and batched Linker refresh

**Status:** Accepted

**Date:** 2026-12-23

**Supersedes:** the single-value Linker protocol of spec-006. ADR-0031 still governs eligibility at `start:finalized`.

**Related requirements:** PRD FR-32, FR-85–FR-86, FR-92–FR-99; feature 011.

**Realized by:** ADD-0001 §§3, 7, 9 and 12; `internal/linkrefresh`, `internal/extension`, `internal/present` and the contracts under `specs/011-link-descriptions/contracts/`.

## Context

A Work list shows which Works exist but not where their pull requests stand. Answering that needs a Linker that can find a link after the Work started, describe a saved one, and do it for every Work without one process each. The core knows no forge, so it cannot read a URL, choose a newer pull request or interpret a status.

## Decision

A link stays one URL per key. Beside it the canonical snapshot (schema 4) keeps `link_details`: a short label, a status word with a tone, when it was checked, and whether the user pinned the value. The core displays these as given. Changing a value discards its description.

The Linker protocol is batched: up to 20 items per run, each asking for discovery (no value) or description (with a value), answered or failed item by item. It replaces the single-value protocol, at `work start` too. A manifest declares `describe` with an optional URL pattern, and may subscribe discovery to `refresh:requested`. Only the Linker knows what "newer" means, so a description item may carry `may_replace`, never set for a value chosen with `work link`.

Refresh runs only when asked for (`work refresh`) or while a resume or archive list is open. It never runs Importers. The administrative lock is held once for all runs, and each Work is saved under its own lock as its Linkers finish; no path takes a Work lock and then the administrative one. A list never waits for a plugin: it shows saved values, rechecks what is stale and not final, and cancels on close.

The public keys for a Work's pull or merge request are `scm.pull_request` and `scm.forked_pull_request`, so lists read the same across forges. `work.base_commit` records where the branch started, which lets a Linker tell the branch's own commits from the base's.

## Alternatives considered

- A separate cache of statuses: a second source of truth, lost or stale independently of the Work.
- Description fields in the SQLite index: it is a rebuildable projection, so the data would not survive a rebuild.
- One process per Work and key: cost grows with the number of Works, and a forge query per Work hits rate limits.
- A background service or timer: state changes while nothing is being looked at, for a lifecycle Work does not otherwise have.
- The core ranking pull requests: it would need forge knowledge.

## Consequences

Linkers written for the old protocol fail until updated, and `github.pull_request` links saved earlier are kept but no longer read by the GitHub plugin. Existing Works stay readable; they have no `base_commit`, so a Linker falls back to Git history. A status is as old as its last check, which `work status` shows.
