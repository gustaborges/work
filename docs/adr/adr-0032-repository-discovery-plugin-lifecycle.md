# ADR-0032: Repository discovery and plugin disable lifecycle

**Status:** Accepted

**Date:** 2026-12-05

**Supersedes:** ADR-0015's plugin-disable retention rule; its other policy decisions remain in force.

**Related requirements:** PRD FR-47 and repository discovery experience.

**Realized by:** ADD §7.2 and repository discovery presentation.

## Context

The repository manager exposes only components provided by enabled plugins. Keeping hidden disabled locators in an editable search order would make its visible sequence differ from the user's stored strategy.

## Decision

Disabling a plugin withdraws all its locator references in the same administration transaction as disablement. Enabling does not restore references. Locator details direct users to plugin management for disablement, without a plugin toggle in the repository journey. Direct repository inspection retains its diagnostic inventory contract.

## Alternatives and consequences

Preserving hidden policy references would retain old positions but make editing ambiguous. Showing unavailable components would contradict the requested interactive inventory. Withdrawal makes the visible strategy predictable and requires users to explicitly add locators again after enabling. No data migration runs on a read; the repository manager filters legacy disabled entries without rewriting configuration.
