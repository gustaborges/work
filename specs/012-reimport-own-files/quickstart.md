# Quickstart: Re-import Own Files

## Automated

```sh
GIT_CONFIG_GLOBAL=/dev/null make test lint
```

## Manual

Prerequisites: an isolated Work home, an active Work, and a manual Importer whose output you can change
between runs (the manual-suite fixture under `tests/fixtures/plugins/` or any local plugin).

| Step | Action | Expected |
|---|---|---|
| 1 | `work import <importer>` | `work: imported <id> <importer> <count>`; `imports` lists each file |
| 2 | Run again, same output | count `0`, no `replaced` |
| 3 | Change one output file and add one, run again | the new content and file are there; line ends `replaced 1` |
| 4 | Edit an imported file, run again | exit 47, message names it; every file unchanged |
| 5 | Delete that file, run again | it is created again |
| 6 | Create your own file at a path the Importer then produces | exit 47; your file unchanged |

No `.work-backup-*` file remains after any step. See [the contract](contracts/cli-work-import.md) and
[data model](data-model.md).

## Results (2026-12-24, linux/amd64)

- `GIT_CONFIG_GLOBAL=/dev/null make test lint` passed on a tree with the seed built (`make seed`).
- `go vet ./internal/...` passed for `GOOS=windows` and `GOOS=darwin`; tests did not run on those platforms.
- Manual steps 1–6 and the backup check were run as `TestReimportOwnFiles`
  (tests/integration/reimport_test.go), which drives the built binary with the manual-suite
  fixture. They were not repeated by hand.
