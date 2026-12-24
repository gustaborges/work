# Contract: Reviewer role and capability providers

## Reviewer manifest

```json
{
  "name": "prism", "role": "reviewer", "display_name": "Prism", "entrypoint": "bin/prism",
  "requires": [
    "prism-diffs-importer",
    {"capability": "scm.pull_request.comments", "into": "context/comments"}
  ],
  "optional": [{"capability": "scm.pull_request.description", "into": "context/description"}]
}
```

Required: `name`, `role`, `entrypoint`, `display_name`. Allowed: `runtime`, `description`, `requires`, `optional`.
Everything else is refused. An item is one of:

- a string naming an Importer in the same manifest;
- an object with `capability` (public semantic key) and an optional `into`.

The same item may appear once across both lists.

## Importer additions

| Field | Rule |
|---|---|
| `provides` | One public semantic key |
| `pattern` | RE2. Requires `provides` and exactly one non-optional `link:` input, whose value it matches |
| `into` | Folder relative to the Work: clean, no `..`, not under `worktree`, not the snapshot |

An Importer needs at least one of `on`, `manual`, `provides`, or a Reviewer in its manifest that names it.
`into` also applies to `work import` and automatic imports.

## Producing an item

1. By name: that Importer. By capability: enabled Importers with that `provides` whose `pattern` accepts the link,
   complete inputs first, then by qualified name.
2. If only `link:` inputs are missing, for each one the first enabled Linker with that `key` and
   `discover.automatic`, whose own inputs are complete, is asked once. What it finds is saved in the Work.
3. The Importer runs under the usual staging rules. On failure the next candidate is tried.
4. Destination: the item's `into`, else the Importer's `into`, else the paths it wrote.

An Importer that cannot produce its content must exit non-zero. "Nothing there" is success with an empty document.
Failure of every candidate is 75 for `requires` and a warning for `optional`.

## Execution

- Started as `<runtime> <entrypoint> ARGS...` in the area's folder, with the terminal as its standard streams.
  No JSON is sent or read, and Work adds no environment variables.
- `work status --json` gives the link, the worktree (`location`), the target (`base_branch`), the merge base
  (`base_commit`) and the head (`head_commit`).
- Other Work commands may run meanwhile. Files written in the area are deleted by the next review.
- A non-zero exit is reported as 77.
