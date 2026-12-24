# Contract: `work import` re-import (amends spec 007)

Amends [the F6 contract](../../007-on-demand-context/contracts/cli-work-import.md). Grammar, selection,
inputs, IPC and exit codes are unchanged.

## Success line

```text
work: imported <id> <alias/name> <count>
work: imported <id> <alias/name> <count> replaced <n>
```

`<count>` stays the number of files and directories newly created. ` replaced <n>` is appended only when
`n` > 0 and counts files whose content changed. Unchanged files are in neither number.

## Refusal

Exit code and category stay `extension-output-refused` (47). The message now names the first offending
path in path order, and no content:

```text
... unsafe or colliding output was refused: "review/comments.md" already exists
... unsafe or colliding output was refused: "review/comments.md" was changed since it was imported
```

"Already exists" covers files this Importer does not own. Nothing in the Work changes, including the record.

## State

A successful run that adds or replaces files updates `imports` in the Work snapshot. It is the only state
`work import` changes; links, metadata and recent access stay as they are.

## Automatic import during `work start`

Records what it adds. Its progress line is unchanged: a new Work has nothing to replace. Refusals keep
their warning token.
