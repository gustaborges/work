# Contract: Starter mode `review`

Amends [the Starter protocol](../../010-link-improvements/contracts/starter-protocol.md). Input is unchanged.
A Starter offers review by listing it in `start_modes` and describing it in `modes.review`:

```json
{
  "start_modes": ["contribution", "fork", "review"],
  "modes": {
    "review": {
      "links": {"scm.pull_request": "https://github.com/owner/repo/pull/123"},
      "meta": {"scm.pull_request.title": "Add link descriptions", "scm.pull_request.author": "octocat"},
      "repository": {"git_fetch_urls": ["https://github.com/owner/repo.git", "git@github.com:owner/repo.git"], "name": "repo"},
      "name": "pr-123",
      "head_ref": "refs/pull/123/head",
      "head_branch": "feature/x",
      "target_branch": "main"
    }
  }
}
```

| Field | Required | Rule |
|---|---|---|
| `links["scm.pull_request"]` | yes | The request's canonical URL; identifies the review |
| `repository` | yes | The target repository, in the usual reference shape with at least one field |
| `head_ref` | yes | Full ref name (`refs/...`), valid for Git |
| `target_branch` | yes | Short branch name, valid for Git |
| `name` | no | Folder name part; unsafe characters become `-` |
| `head_branch` | no | Shown to the user; `head_ref` stands in |
| `meta["scm.pull_request.title"]`, `meta["scm.pull_request.author"]` | no | Strings |

- `links` and `meta` overlay the shared maps, as in the other modes.
- List every address of the repository you know, so the user's access works.
- `work review`: `review` absent from `start_modes` → 72; a missing or invalid required field → 37, naming it.
- `work start`: `review` is removed from the offered modes, and a list left empty counts as absent. The published
  links and metadata of every mode are still validated; missing review fields are not an error there.
