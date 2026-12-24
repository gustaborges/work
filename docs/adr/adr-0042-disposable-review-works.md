# ADR-0042: Reviews are disposable Works in their own area

**Status:** Proposed (accepted by approving the pull request that introduces it)

**Date:** 2026-12-24

**Related requirements:** PRD FR-106–FR-110, FR-115–FR-116.

**Realized by:** ADD-0001 §15; spec-013 contracts.

**Amends:** ADR-0013 (snapshot contents), ADR-0019 (command grammar), ADR-0031 (mode-specific Starter output).

## Context

Reviewing a colleague's pull request needs its code and context, but not a branch, a convention or an archive. `work start` asks for all of them, and the folders it creates for reviews are never cleaned up. Until now a Work's folder and its status were the same word, so there was no place for a Work that is neither ongoing development nor history.

## Decision

- A review is a Work with `start_mode: "review"`, kept in `reviews/<repo>_<name>`. The area is derived from start mode and status in one place (`work.Areas`, `WorkSection.Area`); its status stays `in-progress`. The snapshot becomes schema 6 and adds `head_commit`.
- It is identified by its `scm.pull_request` link, one area per link. The link is saved as pinned, so refresh describes it and never replaces it.
- The worktree is a detached HEAD on the fetched head. `base_branch` is the target branch and `base_commit` the merge base.
- Everything that can fail remotely happens before anything is deleted. A rebuild then empties the area and keeps the Work ID.
- One lock per link covers rebuild, review session, removal and prune. It is separate from the short per-Work lock, so saving a link or an import still works while a reviewer is open.
- Reviews are deleted, never archived. `work review prune` checks the links and deletes the reviews whose status is `final`, which Linkers report only for merged pull requests.
- The Starter describes the mode in `modes.review`, with its own repository, because a review needs the target repository while contribution needs the head's. The Starter's input does not change.

## Alternatives considered

- A third status, `review`: every check for an active Work would need a second value, for a Work that behaves as active.
- Reviews outside the Work model: status, import and refresh would need a second implementation.
- `work start --review`: brings the questions, archive and lists that a review does not want.
- Updating the existing worktree in place: leaves notes and outputs of an older version mixed with the new one.
- Deleting merged reviews when the review list opens: deletes files the user did not ask about.
- The core building `pull/<n>/head` itself: forge knowledge in the core.

## Consequences

What the user writes in a review area is lost when it is rebuilt, removed or pruned, by design; a rebuild and a removal ask first, while running prune is itself the confirmation. Merged reviews stay on disk until then. A pull request that was already merged can be reviewed, but the next prune deletes its area. Older binaries cannot read schema 6 snapshots.
