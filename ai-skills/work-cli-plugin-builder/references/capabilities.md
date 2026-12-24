# Capabilities

A capability is a public name for a kind of content together with its file names and format. An Importer declares it in `provides`, a Reviewer asks for it, and neither needs to know the other. File names are relative to the item's destination folder. Files are UTF-8. Nothing here names a forge.

## `scm.pull_request.comments`

`comments.json`:

```json
{
  "comments": [
    {
      "id": "123", "thread": "T1", "file": "internal/a.go", "line": 42,
      "author": "octocat", "text": "Why not reuse this?", "created_at": "2026-12-24T10:00:00Z",
      "resolved": "unresolved",
      "replies": [{"id": "124", "author": "dev", "text": "Done.", "created_at": "2026-12-24T11:00:00Z"}]
    }
  ]
}
```

- One entry per thread, oldest first, with its answers in `replies`.
- `id` and `thread` are strings, unique within the request. A comment outside a thread uses its own `id`.
- `file` and `line` are absent for general comments and reviews; `line` is also absent when it no longer exists.
- `resolved` is `resolved`, `unresolved` or `unknown`. General comments are `unknown`.
- No comments: `{"comments": []}`.

## `scm.pull_request.description`

`description.md`: the request's description as written. An empty file means there is none. The title is metadata (`scm.pull_request.title`), not part of the file.
