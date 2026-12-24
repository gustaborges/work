# Data Model: Re-import Own Files

## Work snapshot (schema 5)

Additive over schema 4. `Read` accepts 1–5; `Write` emits 5.

```json
{
  "schema": 5,
  "work": {},
  "meta": {},
  "links": {},
  "imports": {
    "review/comments.md": {
      "importer": "github@acme/pr-comments",
      "registration_id": "0123456789abcdef0123456789abcdef",
      "sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
    }
  }
}
```

`imports` is omitted when empty. The key is the file's slash-separated path relative to the Work directory.

| Field | Rule |
|---|---|
| key | Non-empty, relative, clean, no `..` |
| `importer` | A valid `plugin@marketplace/name` reference |
| `registration_id` | A valid source registration id (32 hex or `builtin`) |
| `sha256` | 64 lowercase hex characters |

A document with schema below 5 MUST NOT carry `imports`. Directories are never recorded.

## Updates

On a successful run, every file added or replaced gets an entry for the running Importer, overwriting any
previous entry for that path. Entries whose path differs only in letter case are dropped, so a
case-insensitive filesystem cannot leave two owners for one file. Unchanged files keep their entry.
Entries are never removed because a run stopped producing the file. A run that adds and replaces nothing
does not write the snapshot.

## Classification of a staged file

| Destination | Record for this Importer | Current vs record | Staged vs current | Result |
|---|---|---|---|---|
| Absent | any | — | — | create |
| Regular file | yes | equal | different | replace |
| Regular file | yes | equal | equal | unchanged |
| Regular file | yes | different | any | refuse `modified` |
| Regular file | no | — | any | refuse `exists` |
| Anything else | any | — | — | refuse as today |

A "record for this Importer" means both `importer` and `registration_id` match.
