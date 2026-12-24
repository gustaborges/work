# Validation record

## Baseline

- Core: develop `546755f`, spec commit on top. Sibling marketplace: `aa7b18d` (github v1.3.0).
- Role switch sites audited for the new role: `plugin/manifest.go`, `registry/registry.go`; `extension`, `locator`, `repoconfig` and `pluginadmin` select roles explicitly and ignore it.
- Exit codes allocated from 68.
- Authority: ADR-0040, PRD FR-100–97 and ADD §14 drafted; ADR stays Proposed until the pull request is approved.

## Automated (2026-12-23, linux/amd64, Go 1.26.4)

- `go test ./...` (with `GIT_CONFIG_GLOBAL=/dev/null`) and `make lint`: pass.
- `make seed-all` and `go test ./seed`: pass; `go vet` for windows and darwin: pass. Windows and macOS tests run only in CI.
- Coverage added: schema subset, initial view choice, page validation and cursors, reads leaving no state, personalization across clones and dormant owners, journal rollback of the new image, browser pagination/staleness/retry/small terminal, PTY hand-off into `start`, scaffold provider, GitHub provider with a fake runner.
- Sibling marketplace: `python3 -m unittest discover -s tests` passes (commit `9500b7d`).
- Skill references regenerated with `go generate ./ai-skills/...`, reviewed, then `make skill-lock`.

## Live smoke (authenticated `gh`, read-only, repository cli/cli, temporary WORK_HOME)

- `github-issues@builtin`: open, assigned and unassigned views; search; cursor continuation: pass.
- `github@work` from the sibling branch: install and open list: pass.

## Not done

- Creating a Work from a real GitHub item (quickstart 8) and the missing-auth/network cases against real `gh`; the latter are covered only with a fake runner.
- A fake `gh` executable fixture and a two-marketplace fixture catalog (T003): tests install one Go fixture provider twice instead.
- Visual check of colour profiles (ANSI16/256, light background, NO_COLOR) for the browser; it reuses the shared theme but has no per-profile test.
- No automated end-to-end of sibling and builtin providers together, or of the Starter collision between them (T042).
- Stale concurrent configuration write and provider re-registration have no dedicated test.
- GitHub search truncates at 1,000 results without an in-product notice.
