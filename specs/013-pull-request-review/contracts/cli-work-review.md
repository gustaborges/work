# Contract: `work review`

```text
work review <link> [--yes] [-- ARGS...]
work review resume
work review remove
work review prune
work review                 # help, exit 0
```

`--json` is refused, as on other mutations. `resume`, `remove` and `prune` take no
arguments; `resume` and `remove` need a terminal (2).

## `work review <link>`

1. Bootstrap and first-run setup, as `work start`. Without a terminal, a workspace root must already be set.
2. Match and run the Starter; validate `modes.review`.
3. Lock the review. If it exists, confirm the rebuild (default No). `--yes` accepts it; without a terminal and
   without `--yes`, usage error (2).
4. Choose the reviewer: one is used, none skips steps 7–8, several open a list each time. Reviewers with a
   required item nobody can provide are shown disabled with the reason. Without a terminal, several fail (74).
5. Locate the clone, choosing when several match.
6. Fetch, then create or rebuild the area.
7. Produce each `requires` item, then each `optional` one.
8. Open the reviewer.

Cancelling before step 6 changes nothing. Results go to stdout, before the reviewer opens:

```text
work: review 01J...
work: path /home/me/work/reviews/repo_pr-123
```

Progress, warnings and `note: no reviewer is installed` go to stderr. The terminal ends in the area's folder
on success, on a missing required item and on a reviewer failure.

## `work review resume`

Opens the list and deletes nothing:

```text
  Resume a Review

❯ repo_work  Add link descriptions                     #69 open
  octocat • feature/x • 2 hours ago

  ↑↓ move  enter go  r review  / filter  o open link  q/esc quit
```

Enter records the access and moves the terminal to the area. `r` runs `work review <saved link>`. Status updates
follow the `work resume` list, always for `scm.pull_request`. With no reviews: `note: no reviews to resume`, exit 0.

## `work review remove`

The same list without `r`, then a confirmation naming the folder (default No). Prints
`work: removed review <id>  (<repo> <label>)`. If the
terminal was inside, it moves to the workspace root.

## `work review prune`

1. Checks the `scm.pull_request` status of every review whose saved status is not final, as `work refresh` does.
2. Deletes each review whose status is final, printing the same `removed` line. No confirmation, no terminal needed.
3. Skips a review in use or holding the current directory, with a note on stderr.

With nothing to delete: `work: nothing to prune`, exit 0. If a check failed, the saved status is used, the other
reviews are still pruned, and the command ends with `refresh-failed` (67).

## Changes to other commands

| Command | Change |
|---|---|
| `work status --json` | Adds `start_mode`, `base_branch`, and, when known, `base_commit` and `head_commit`. Text output is unchanged |
| `work refresh` | Includes reviews |
| `work resume`, `work archive` | Do not list reviews; naming one is a usage error (2) that points to `work review` |
| `work start` | Ignores `review` in `start_modes` |

## New exit codes

| Code | Token | When |
|---|---|---|
| 72 | `review-unsupported` | The Starter does not offer review |
| 73 | `review-fetch-failed` | The head or target branch could not be fetched, or they share no history |
| 74 | `reviewer-ambiguous` | Several reviewers and no terminal |
| 75 | `review-context-missing` | A required item could not be produced |
| 76 | `review-busy` | Another review command is using the area |
| 77 | `reviewer-failed` | The reviewer could not start or exited with an error |

A malformed or incomplete `modes.review` is `starter-response-invalid` (37).
