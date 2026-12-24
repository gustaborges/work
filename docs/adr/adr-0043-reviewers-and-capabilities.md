# ADR-0043: Reviewers ask for capabilities, Importers provide them

**Status:** Proposed (accepted by approving the pull request that introduces it)

**Date:** 2026-12-24

**Related requirements:** PRD FR-111–FR-114.

**Realized by:** ADD-0001 §15; spec-013 contracts.

**Amends:** ADR-0000 (one JSON object per process), ADR-0012 (component roles and Importer fields), ADR-0041 (where imported files go).

## Context

A review tool needs the pull request's comments and description, which only forge plugins can fetch. If the tool names those plugins, it works with one forge and breaks when they are renamed. It also needs the terminal, which no component receives today.

## Decision

- A sixth role, `reviewer`, declares `requires` and `optional` items. An item is a capability or an Importer of the same package; components of other packages cannot be named.
- An Importer may declare `provides` (one capability), `pattern` (the links it understands) and `into` (its default folder). A capability is a public semantic key whose file names and format are its contract. The core compares names and never reads content.
- During a review only the reviewer's items run. Any enabled provider serves: those with their inputs present first, then by qualified name, trying the next on failure. A missing link may be discovered on demand by one Linker, without chaining.
- Files are placed by the core after the Importer finishes: the reviewer's `into`, else the Importer's, else its own paths. The Importer is not told. The placed tree passes the checks of ADR-0041 unchanged.
- The reviewer is started with the user's terminal in the area's folder, with no JSON and no added environment variables. It learns about the area from `work status --json`, so running it by hand works the same.
- The administrative lock is held only while the reviewer starts, not while it runs.
- Several reviewers are always an explicit choice, never remembered, as with Starters (ADR-0004).

## Alternatives considered

- Naming Importers of other plugins, or inter-plugin dependencies: couples the reviewer to a forge and to package names.
- A user preference among providers of a capability: configuration for a choice whose outcomes are equivalent by contract.
- Passing the area to the reviewer through arguments or variables: a second contract that fails when the tool is run by hand.
- Letting the reviewer import what it needs: loses staging, ownership and the diagnostics Work already has.
- Holding the administrative lock for the whole session: would block plugin commands and refresh for hours.

## Consequences

A reviewer works with any forge whose plugin provides the capabilities. Changing the format of a capability breaks its readers, so each format is documented and changes through the authoring guidance. Updating a plugin while its reviewer is open replaces the files under the running process; the session is the user's to restart.
