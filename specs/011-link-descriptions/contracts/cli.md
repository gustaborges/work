# Contract: CLI

## `work refresh [WORK|PATH]...`

No argument: every active Work. Each argument is a Work ID or a path inside a Work; duplicates
count once. All are resolved before anything runs.

```text
stderr  work: running github@work/github-pr-linker (refresh)
stdout    repo_work           automatic-link-discovery-2     #433  open     new
stdout    repo_work           homebrew-distribution          #431  merged   was open
stdout    repo_realizzo-plus  gdrive-backup                  #12   open     not checked, last seen 3 hours ago
stdout    repo_realizzo-plus  calculator                     -
stdout  work: checked 4 Works: 1 new, 1 changed, 1 failed
```

- Rows follow the lists' order (most recently opened first); a Work's keys sort by name.
- A link without a label shows its URL. Control characters in any column are escaped.
- In a terminal, a warning about one Work starts its summary with `<repo>  <slug or branch>`;
  the non-interactive line names the Work id, as elsewhere.
- Last column: empty, `new`, `was <status>`, `was <label> <status>` when the link was replaced
  (counted as `changed`), or `not checked, last seen <age>`
  (`not checked` when no link was ever seen, even if an earlier check found nothing).
- Summary counts: `new`, `changed`, `failed` when non-zero, else `no changes`.
- No eligible Linker for any Work: `work: nothing to refresh: no installed Linker supports these
  Works`, exit 0.
- Exit 0; `refresh-failed` (67) if any item or run failed; `cancelled` (20) on interrupt, with
  finished batches kept.
- `--json` is rejected with `usage`.

### Argument errors (nothing is refreshed)

| Argument | Category | Summary |
|---|---|---|
| no such ID or path | `target-not-found` (21) | `no Work has that id, and no such path exists` |
| path outside every Work | `target-not-found` (21) | `<path> is not inside a Work` |
| archived Work | `target-archived` (22) | `that Work is archived` |
| damaged snapshot | `snapshot-unreadable` (25) | existing message, naming the file |

Hint for the first two: run `work refresh` with no arguments.

## Paths in `status`, `resume`, `archive`

Same ID-then-path resolution. Existing outcomes are kept: `status` and `resume` fail as for an
unknown or archived ID; `archive` prints its per-target note and continues.

## `work status`

Existing lines are unchanged. After a link line, when details exist:

```text
work: link scm.pull_request https://github.com/o/r/pull/433
work: link-status scm.pull_request #433 open (checked 2026-12-23T20:00:00Z)
```

`--json` gains `link_details`, shaped as in the snapshot; absent when empty.

## Settings (`work.json`)

```json
{ "list_links": ["scm.pull_request"], "link_freshness": "10m" }
```

Both optional. `list_links: []` removes the column and disables background refresh. An invalid
key or duration fails like any invalid config (`bootstrap-failed`).
