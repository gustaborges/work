# Validation record

## Baseline

- Core: develop `546755f`, spec commit on top. Sibling marketplace: `aa7b18d` (github v1.3.0).
- Role switch sites audited for the new role: `plugin/manifest.go`, `registry/registry.go`; `extension`, `locator`, `repoconfig` and `pluginadmin` select roles explicitly and ignore it.
- Exit codes allocated from 67.
- Authority: ADR-0039, PRD FR-92–97 and ADD §14 drafted; ADR stays Proposed until the pull request is approved.
