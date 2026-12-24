# Quickstart: Pull Request Review

## Automated

```sh
GIT_CONFIG_GLOBAL=/dev/null make test lint
```

## Manual

Prerequisites: an isolated Work home, a clone of a repository in a search root, and a fixture plugin with a
review-capable Starter, a Reviewer (`tests/fixtures/plugins/review-suite`) and its Importers.

| Step | Action | Expected |
|---|---|---|
| 1 | `work review <link>` | the reviewer opens in `reviews/<repo>_pr-<n>`; files are in the declared folders |
| 2 | Close it | the terminal is in that folder; `git -C worktree status` says detached; the clone has no new branch |
| 3 | `work status --json` | link, worktree, `base_branch`, `base_commit`, `head_commit` |
| 4 | Write a note, run step 1 again, answer No | the note is still there |
| 5 | Same, answer Yes | the note is gone, the ID is the same |
| 6 | Make the remote unreachable, run it with `--yes` | it fails; the area is unchanged |
| 7 | Make a required Importer fail | exit 75, names the item; the area stays; the reviewer does not open |
| 8 | Make an optional one fail | a warning; the reviewer opens |
| 9 | Run step 1 in a second terminal with the reviewer open | exit 76 |
| 10 | `work review resume`: Enter; then again and `r` | goes to the folder; starts the review over after a confirmation |
| 11 | `work resume`, `work archive` | the review is not listed |
| 12 | Merge the request, `work review prune` | the area is reported and deleted; open and closed ones stay |
| 13 | `work review remove` | after a confirmation, folder, worktree and row are gone |

See [the commands](contracts/cli-work-review.md) and [data model](data-model.md).
