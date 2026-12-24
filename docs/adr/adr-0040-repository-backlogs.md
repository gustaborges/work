# ADR-0040: Repository backlogs and the backlog-provider role

**Status:** Proposed (accepted by approving the pull request that introduces it)

**Date:** 2026-12-23

**Related requirements:** PRD FR-100–FR-105.

**Realized by:** ADD-0001 §14; spec-011 contracts.

**Amends:** ADR-0012 (component roles), ADR-0019 (command grammar).

## Context

Finding the next piece of work happens outside Work today. Trackers differ per repository, so the core cannot know any of them, and browsing must not become a second way to create Work.

## Decision

- A fifth component role, `backlog-provider`, answers `discover` and `list` requests over the existing one-object stdin/stdout contract, bounded in size (1 MiB) and time (30 s), under the guarded invocation used by other components.
- `work backlog [repository]` browses interactively and hands the selected item URL to the ordinary `work start` journey. `work repository backlog …` offers the same data and personalization non-interactively.
- View identity is the registered component, its source registration and the view ID. Stored personalization lives in `state/repository_backlogs.json`, published by the administrative journal; no items are persisted.
- Read commands are pure with respect to domain state: they never bootstrap, repair or record preferences. Listing views and items runs provider code under the administration lock; showing stored configuration runs nothing.
- No provider ships in the binary. GitHub Issues is the `github` plugin of the official online marketplace, and the included offer is unchanged.

## Alternatives considered

- Tracker clients in the core: couples releases to third-party APIs.
- Folding listing into Starters: a Starter turns one argument into one repository reference and has no paging or configuration.
- A builtin GitHub package: ties tracker changes to core releases, adds a second integration next to the marketplace `github` plugin, and makes the two compete for issue URLs.

## Consequences

A fresh installation has no backlog until a provider plugin is installed. Plugin authoring guidance must cover the new role.
