# ADR-0038: Shared TUI hierarchy and responsive spacing

**Status:** Accepted

**Date:** 2026-12-06

**Supersedes:** ADR-0021 only for the wizard's top ruler and focused-option presentation. Its alternate-buffer lifecycle, state transitions, receipt publication and public presentation boundary remain in force.

**Related requirements:** PRD FR-53–FR-57, FR-60–FR-61, FR-64, FR-83 (presentation continuity); spec-003 FR-002, FR-006, FR-008–FR-010, FR-031.

**Realized by:** ADD-0001 §12.2–§12.3; `internal/present` and spec-003 presentation contracts.

## Context

The import/archive picker establishes a clear hierarchy for identity, metadata, focus and key hints. Other screens still use different focus treatments, a prominent wizard ruler and footer text with uniform emphasis. Fixed chrome budgets can hide controls when hints wrap or entries span several lines.

## Decision

Share the picker's presentation helpers across wizard primitives and standalone plugin, repository and convention managers. Titles, focus markers and active tabs use Primary. Focused names use bold terminal foreground; metadata stays muted. A quiet background tint spans focused rows where the terminal supports it. Textual focus and checkbox selection remain independent, and warning, error and destructive colors retain their meaning.

The wizard begins with its optional journey title, accepted receipts and active step context, with no top ruler. A muted separator introduces footer controls. Keys use terminal foreground and descriptions use Muted; hints wrap as complete bindings and describe the current screen's supported controls.

Multiline list entries have one blank line between entries, with identity and metadata moving together. Single-line lists remain compact. Layout reserves the measured header, status and wrapped-footer heights before allocating content. Below 16 terminal rows decorative gaps yield to controls; below 12 the footer separator yields too. The active control takes priority over retained receipt history. These choices leave command flows, keyboard semantics, confirmations and output contracts intact, including the existing import/archive presentation.

## Alternatives considered

- Retain separate renderers and tune each screen independently: repeated styling and height calculations would continue to drift.
- Keep the top ruler and accent or reverse-color names: this gives decoration and identity the same emphasis and differs from the established picker hierarchy.
- Preserve generous spacing at every size: small terminals would lose complete entries and essential controls.

## Consequences

The screens share one visual vocabulary without a navigation redesign, new palette or dependencies. Models still own their state machines and supported bindings. Height accounting must include wrapped controls and complete entry heights, and cursor coordinates must use the same layout as rendered input. Reduced palettes use the existing marker and bold treatment; color-disabled output retains plain textual markers. Presentation tests cover resizing, entry boundaries, supported hints and terminal profiles alongside the existing PTY flow tests.
