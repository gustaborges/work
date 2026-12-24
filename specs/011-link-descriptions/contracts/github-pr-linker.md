# Contract: GitHub pull request Linker

## Discovery

Inputs: `worktree_path`, `branch`, `base_branch`, optional `base_commit`.

1. **Push repository**: the GitHub repository of the branch's push remote
   (`branch.<b>.pushRemote`, `remote.pushDefault`, `branch.<b>.remote`, else `origin`). Only the
   *remote* is taken from configuration, never a branch name from the upstream.
2. **Start point**: `base_commit`; else the oldest entry of the branch reflog; else
   `git merge-base <base_branch> <branch>`.
3. **Own commits**: `git rev-list --first-parent --no-merges <start>..<branch>`. None: nothing
   found, and GitHub is not asked.
4. **Candidates**: pull requests with head ref name `<branch>` and head repository equal to the
   push repository, in that repository and, if it is a fork, its parent.
5. **Evidence**: keep candidates whose commits include one of the own commits.
6. Choose open (including draft) over merged or closed, then the highest number.

Not a GitHub remote: nothing found. `gh` and REST both unusable: per-item `error`.

## Replacement (`may_replace`)

Describe the saved pull request and run discovery. Answer with the discovered one, its `value`
included, only when it ranks above the saved one by rule 6; otherwise describe the saved one.
If discovery fails, still describe the saved one.

## Description

| GitHub | text | tone | final |
|---|---|---|---|
| open, draft | `draft` | `neutral` | no |
| open | `open` | `success` | no |
| merged | `merged` | `info` | yes |
| closed, not merged | `closed` | `danger` | no |

Label `#<number>`. A URL the query cannot read (not found, no access): per-item `error`.

## Cases that must pass

| Case | Result |
|---|---|
| branch with commits, open PR | linked, `open` |
| new branch without commits, tracking `origin/develop` (marketplace 1a8caf0) | nothing |
| old merged PR, same branch name, new commits | nothing |
| own PR merged with a merge commit, base updated | linked, `merged` |
| own PR squash-merged | linked, `merged` |
| local branch behind the PR head | linked |
| base merged into the branch, bringing other PRs' commits | only the own PR |
| fork: PR in the parent, head in the user's fork | linked |
| someone else's fork with the same branch name | nothing |
| saved PR closed, newer PR from the branch | replaced |
| saved PR merged, more commits, newer PR | replaced |
| saved PR open, newer PR already closed | saved one kept |
| `may_replace` absent | saved one described |
