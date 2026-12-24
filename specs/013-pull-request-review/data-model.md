# Data Model: Pull Request Review

## Work snapshot (schema 6)

Additive over schema 5. `Read` accepts 1–6; `Write` emits 6.

```json
{
  "schema": 6,
  "work": {
    "id": "01J...", "status": "in-progress", "start_mode": "review",
    "starter": "github-pr-starter", "branch": "feature/x",
    "base_branch": "main", "base_commit": "<merge base>", "head_commit": "<head>",
    "created_at": "...", "last_accessed_at": "..."
  },
  "meta": {"scm.pull_request.title": "Add link descriptions", "scm.pull_request.author": "octocat"},
  "links": {"scm.pull_request": "https://github.com/owner/repo/pull/123"},
  "link_details": {"scm.pull_request": {"pinned": true}}
}
```

| Rule for `start_mode: "review"` | |
|---|---|
| Schema | 6 or later |
| `slug`, `branch_convention` | Absent |
| `base_commit`, `head_commit` | Required, full object names |
| `status` | `in-progress` only |
| `links["scm.pull_request"]` | Required, pinned |
| `branch` | The head branch, or `head_ref` when the Starter gives none |

`head_commit` is absent for every other start mode.

## Areas

| Start mode | Status | Folder |
|---|---|---|
| `review` | `in-progress` | `<workspace>/reviews/<repo>_<name>/` |
| other | `in-progress` | `<workspace>/in-progress/<repo>_<branch>/` |
| other | `archived` | `<workspace>/archived/<date>-<repo>_<branch>/` |

The index (`work.db`) has no schema change: `start_mode` is already a column. The active list excludes reviews,
and a review list includes only them.

## Life of a review

| Event | Folder | Snapshot | Index |
|---|---|---|---|
| New review | created | written | row added |
| Rebuild | emptied and refilled | ID and `created_at` kept; `imports` and `meta` replaced; links reset to the Starter's, keeping the saved status of an unchanged link | row updated |
| Go to it | — | `last_accessed_at` | row updated |
| Removal, prune | deleted | deleted | row deleted |

## Starter mode `review`

`starter.ReviewMode`: links and meta (as in other modes), `repository`, `name`, `head_ref`, `head_branch`,
`target_branch`. See [the contract](contracts/starter-review-mode.md).

## Manifest and registry

| Role | New fields |
|---|---|
| `importer` | `provides` (public semantic key), `pattern` (RE2), `into` (relative folder) |
| `reviewer` | `display_name` (required), `description`, `requires`, `optional` (items) |

An item is `{"capability": key, "into": folder?}` or the name of an Importer in the same manifest. Rules are in
[the reviewer contract](contracts/reviewer.md). The same fields are recorded in `registry.json`.
