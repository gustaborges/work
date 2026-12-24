# Contract: Linker protocol and manifest

Replaces the single-value Linker protocol of spec 006.

## Manifest

```json
{
  "name": "github-pr-linker",
  "role": "linker",
  "key": "scm.pull_request",
  "entrypoint": "bin/github-pr-linker.py",
  "runtime": "python3",
  "discover": {
    "automatic": true,
    "on": [{ "event": "refresh:requested" }],
    "inputs": ["work:worktree_path", "work:branch", "work:base_branch",
               "work:base_commit:optional"]
  },
  "describe": {
    "pattern": "^https://github\\.com/[^/]+/[^/]+/pull/[0-9]+/?$",
    "inputs": ["work:worktree_path:optional"]
  },
  "manual": { "display_name": "GitHub pull request" }
}
```

- A Linker needs at least one of `discover`, `describe`, `manual`.
- `describe` is an object; `pattern` (RE2) and `inputs` are optional. Unknown fields fail.
- `refresh:requested` is valid in `discover.on` only; in an Importer's `on` it fails validation.

## Request (stdin)

```json
{"items": [
  {"id": "1", "inputs": {"worktree_path": "/w/a", "branch": "feature/a", "base_branch": "origin/develop"}},
  {"id": "2", "value": "https://github.com/o/r/pull/431", "may_replace": true,
   "inputs": {"worktree_path": "/w/b", "branch": "feature/b", "base_branch": "origin/develop"}}
]}
```

1 to 20 items. No `value` means discover; a `value` means describe. With `may_replace`, the
Linker may instead answer with a more recent link for that Work, described.

## Response (stdout)

```json
{"items": [
  {"id": "1", "value": "https://github.com/o/r/pull/433", "label": "#433",
   "status": {"text": "open", "tone": "success"}},
  {"id": "2", "error": "HTTP 401"}
]}
```

- Omitted item, or empty output or `{}`: nothing found.
- At `start:finalized`, an item error suggests `work refresh` only when a refresh would ask this
  Linker to discover again.
- Discovery: `value` is required to report a find; `label` and `status` are optional.
- Description: `value` is absent or equal to the one sent. A different `value` replaces the
  link and is accepted only when the item had `may_replace`.
- `status.final` (optional boolean): background refresh no longer checks this link.
- `error`: non-empty string; no other field besides `id`.

**Invalid response** (whole run, nothing saved for it): not one JSON object, a non-empty object without `items`, `items` not an array, an unknown or repeated `id`, or output over the size limit.
**Invalid item** (that item only, warning): empty `value`, a different `value` without
`may_replace`, a bad `label`, `status` or `tone` (see data-model). Exit status non-zero fails the
run. stderr follows the existing rules.

## Eligibility, per (Work, key)

Enabled component; key equals the Linker's stored key; required inputs resolve; and either

- no link: `discover.automatic` and a subscription matching the event and Starter; or
- link present: `describe` declared and `pattern` absent or matching.

`may_replace` is set on a description item when the link was not set with `work link` and the
same Linker is also eligible to discover it; its inputs are then those of `discover` and
`describe` together. When several Linkers answer with different replacements, the first by
qualified name wins, with a warning.

At `start:finalized` only the first applies (unchanged, ADR-0031). All decisions and inputs are
fixed before any process starts.
