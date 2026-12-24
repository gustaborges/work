# Data Model: Link Descriptions and Refresh

## Work snapshot (schema 4)

```json
{
  "schema": 4,
  "work": { "…": "…", "base_commit": "aa7b18d0…(40 hex)" },
  "meta": {},
  "links": { "scm.pull_request": "https://github.com/o/r/pull/433" },
  "link_details": {
    "scm.pull_request": {
      "label": "#433",
      "status": { "text": "open", "tone": "success" },
      "checked_at": "2026-12-23T20:00:00Z"
    },
    "github.issue": { "checked_at": "2026-12-23T20:00:00Z" }
  }
}
```

| Field | Rules |
|---|---|
| `work.base_commit` | Optional; set at creation; immutable. |
| `link_details` | Optional map; key is the stored link key. |
| `label` | 1–32 characters, no control characters. |
| `status.text` | 1–32 characters, no control characters. |
| `status.tone` | `neutral`, `info`, `success`, `warning`, `danger`. |
| `status.final` | Optional boolean, omitted when false. |
| `pinned` | Optional boolean; true when the value was set with `work link`. |
| `checked_at` | RFC 3339 UTC; last check that got an answer. |

Schemas 1–3 are still read; every write emits 4.

## Transitions of one (Work, key)

| State | Event | Result |
|---|---|---|
| no link, never checked | discovery finds nothing | `checked_at` only |
| no link | discovery finds a value | link set; details from the same item; provenance `discover` |
| link | description answered | details replaced; `pinned` kept |
| link, not pinned | answer with a different value (`may_replace`) | link and details replaced; provenance `discover` |
| link | item omitted by every Linker asked | label and status removed, `checked_at` updated |
| any | item error, or run failed | unchanged |
| link | `work link` sets a value | details removed, `pinned` set |
| link | a Starter sets a value | details removed, not pinned |
| link changed or Work archived since the item was sent | reply arrives | discarded |

A key with no eligible Linker is left untouched.

**Due** (background): key is in `list_links`, a Linker is eligible, `status.final` is not true,
and `checked_at` is missing or older than `link_freshness`. `work refresh` ignores the last two.

## Refresh item (in memory)

`{id, work ID, stored key, sent value or none, per-Linker inputs}`. `id` is opaque and unique
within one run.

## Configuration

`list_links: []string` (public link keys), `link_freshness: string` (duration ≥ 0).
