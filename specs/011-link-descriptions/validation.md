# Validation: Link Descriptions and Refresh

## Baseline (T001, 2026-12-23, Linux, go1.26.4)

Base: `origin/develop` at 546755f (includes #66, shared TUI presentation). ADR-0038 is taken
by that change, so this feature's decision record is ADR-0039.

| Check | Result |
|---|---|
| `GIT_CONFIG_GLOBAL=/dev/null make test` | pass (after `make seed`, which a fresh worktree needs) |
| `make lint` | pass |
| `python3 -m unittest discover -s tests` (marketplace) | 3 tests pass |

No pre-existing failure.

## Final (T042, 2026-12-23, Linux, go1.26.4)

| Check | Result |
|---|---|
| `GIT_CONFIG_GLOBAL=/dev/null make test` | pass |
| `make lint` | pass |
| `go test -race` on the CI package list, `internal/linkrefresh` and the concurrency journeys | pass |
| `go vet` cross-compiled for `windows` and `darwin/arm64` | pass |
| `python3 -m unittest discover -s tests` (marketplace) | 26 tests pass |
| SC-001, 20 Works, Linker never answering | list opens 1 ms later than with no link column (49 ms and 50 ms) |

## Quickstart

Run under a temporary `HOME`, with the built CLI, the GitHub plugin installed from the
marketplace worktree and a stand-in `gh` that answers the GraphQL query.

| Step | Result |
|---|---|
| 1–2 | no commit: `-`; commit and open pull request: `#7 open new`, `status .` shows `link-status` |
| 3 | `#7 merged was open` |
| 4–5 | not run by hand; covered by `tests/integration/link_lists_pty_test.go` with the fixture Linker |
| 6 | `is not inside a Work`, exit 21 |

The GraphQL query was also run once, read-only, against the public `cli/cli` repository:
GitHub accepted it and a missing pull request came back as an error on its own item.

## Not verified

- Native Windows and macOS were not run locally. CI passed on both (and Linux) for PR #67 at c7b8943; the PTY tests are Unix-only, so they did not run on Windows.
- A real push and pull request on GitHub, and the REST fallback against the real API.

## Differences from the task list

- The 20-Work timing case (T029) is in `tests/integration/link_lists_pty_test.go`, because it
  needs a terminal, not in the cross-platform `performance_test.go`.
