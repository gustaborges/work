# ADR-0033: Import and archive pickers

**Status:** Accepted

**Date:** 2026-12-06

**Supersedes:** the single-Importer, eligible-only selection of the F6 `work import` contract.

**Related requirements:** PRD FR-13, FR-14, FR-30.

**Realized by:** `present.Picker`; the F2 archive and F6 import CLI contracts.

## Context

Both commands used a linear prompt sequence. It could not return to a previous screen or inspect an item, and import hid the Importers that could not run, leaving no way to learn why.

## Decision

Each command uses one persistent full-screen picker: filterable multi-selection, details, and a review whose focus starts on the rejecting choice. Execution happens after the picker closes, as plain progress lines in the terminal.

Import accepts several Importers and runs them one by one, each committed on its own. It lists unavailable Importers with their requirements. A direct `work import <importer>` in a terminal is reviewed too.

## Alternatives and consequences

Showing progress inside the full screen would need a final acknowledgement to keep results readable; scrollback already keeps them. Stopping a batch at its first failure would leave independent imports undone, so only failures that make later imports unsafe stop it. An interactive direct import now takes one more keystroke; scripts are unaffected.
