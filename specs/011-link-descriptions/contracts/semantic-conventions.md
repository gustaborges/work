# Work Semantic Conventions — version 1.1

Extends version 1 (`specs/006-automatic-start-context/contracts/semantic-conventions.md`);
grammar, ownership and value rules are unchanged.

## Added public keys

| Key | Section | Meaning | Representation |
|---|---|---|---|
| `scm.pull_request` | link | the pull request or merge request the Work relates to | absolute URL |
| `scm.forked_pull_request` | link | the pull or merge request a fork-mode Work started from | absolute URL |
| `scm.pull_request.number` | meta | that request's number in its repository | integer ≥ 1 |

## Removed

`github.pull_request`, `github.pull_request.number` and `github.forked_pull_request`, replaced by
the keys above. `github.issue` is unchanged.

## Added work fact

`work:base_commit`: full object ID the Work's branch was created from. Absent on Works created
before this version, so declare it `:optional`.

## Status words for `scm.pull_request`

Plugins SHOULD use `open` (success), `draft` (neutral), `merged` (info, final) and `closed`
(danger), so lists read alike across forges. Work does not check this.
