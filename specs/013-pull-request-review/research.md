# Research: Pull Request Review

## R1. Separating area from status

**Decision**: `work` gains `Areas` (`in-progress`, `reviews`, `archived`) and `WorkSection.Area()`: `reviews`
for start mode `review`, otherwise the status. `reconcile`, `workcontext`, `extension.publicationContext`,
`create` and `workspace` use them instead of comparing folder names with statuses.
**Rationale**: One definition; a review stays `in-progress`, so status, import and link code needs no second value.
**Alternatives**: A `review` status (touches every active check); an `area` field (derivable, can disagree).

## R2. Identity and folder name

**Decision**: The `scm.pull_request` link published by the Starter identifies the review, so review mode
requires it. Reviews are found by reading the snapshots in `reviews/`. A new folder is `<repo>_<name>`, where
`<repo>` is the clone's folder name and `<name>` comes from the Starter, or is the branch plus 8 hex digits of
the link's SHA-256. Anything outside letters, digits, `.` and `-` in `<name>` becomes `-`, so the last `_`
always separates the two. If the folder is taken by another link, the same hash is appended.
**Rationale**: The published link is already normalized, unlike what the user typed. The index already recovers
the repository name from the folder.
**Alternatives**: Identity by folder name (homonymous repositories collide).

## R3. Fetching

**Decision**: `git fetch --no-tags` of `head_ref` and `refs/heads/<target>` into
`refs/work/reviews/<lock key>/{head,target}`, resolve both and the merge base, create the worktree, delete the
refs. The source is the clone's remote whose fetch URL is one of the Starter's `git_fetch_urls`; if none is,
each declared URL in order; with no URLs, `origin`. No terminal prompt, as in other fetches.
**Rationale**: Private refs avoid racing on `FETCH_HEAD`. The worktree's HEAD keeps the commits alive once the
refs are gone. A matching remote reuses the user's credentials, and no equivalence between SSH and HTTPS
addresses is assumed (ADR-0016); a Starter lists both.
**Note**: No merge base (unrelated or shallow history) fails before anything is created, with a hint to
unshallow the clone.

## R4. Rebuild order

**Decision**: Starter → lock → confirm → choose reviewer → locate clone → fetch → under the per-Work lock:
remove the worktree, delete everything but the snapshot, add the worktree, write the snapshot, update the
index. The folder itself is kept, so a shell inside it stays valid.
**Rationale**: Only local steps remain after the deletion starts. If they are interrupted, the old snapshot
still identifies the review, and running the command again repairs it. A new area is rolled back entirely.
**Alternatives**: Building beside and swapping (worktrees record their path, and there is nothing to preserve).

## R5. Locks

**Decision**: `review-<sha256(workspace, link)>` with no waiting, from after the Starter until the reviewer
exits; also taken by removal and prune. The per-Work lock is taken only around each write. Order: review →
administrative → Work; nothing takes the review lock while holding another.
**Rationale**: `work import`, `work link` and refresh must work beside an open reviewer (FR-028).

## R6. Deleting safely

**Decision**: `review.Remove` accepts only a real directory (no symlink) directly under `<workspace>/reviews`
whose snapshot is a review with the expected ID. It steps out of the folder when the process is inside it, removes
the worktree through its source repository when reachable, then deletes the folder and the index row. It uses
the same function for prune.

## R7. Importers without an activation

**Decision**: `ImportParams.Automatic`/`Starter` become a `Select` callback that re-reads the chosen component
under the lock, with three policies: automatic, manual and review.
**Rationale**: A boolean cannot carry a third policy, and each caller already knows its own rule.

## R8. Placement (`into`)

**Decision**: The Importer writes to `output_dir` as today. After it succeeds, `Stage.Place(into)` moves its
output under the destination inside the stage, and `staging.Build` runs on the result.
**Rationale**: Collision, reserved path, ownership and rollback rules apply unchanged, and the Importer cannot
tell where its files go.
**Alternatives**: A sub-folder as `output_dir` (reveals the destination and lets `..` escape it); a prefix
parameter in `Build` (every path rule would handle two forms).

## R9. Resolving an item

**Decision**: `extension.Provide` handles one item. Candidates are the enabled Importers with that `provides`
whose `pattern` accepts the value of their one required link. Order: inputs complete first, then qualified
name. A candidate missing only links gets one on-demand discovery per link, by an enabled Linker with
`discover.automatic` whose inputs are complete. A missing `work:` or `meta:` input disqualifies it. A pattern is
checked after discovery when the link was missing.
**Rationale**: Mirrors static eligibility (ADR-0012): nothing starts only to find out whether it could.
**Constraint**: `pattern` requires exactly one non-optional `link:` input, so what it matches is never ambiguous.
It applies only here; `work import` still offers the Importer by its inputs.

## R10. Refresh in reviews

**Decision**: The reviewed link is saved `pinned`, which already stops replacement, and `RefreshQueries` skips
discovery for review Works.
**Rationale**: Reuses the existing rule; Linkers in a review run only on demand.

## R11. Running the reviewer

**Decision**: `ipc.StartInteractive` runs the target with the process's own stdin, stdout and stderr, the area as
directory and the pass-through arguments, in the foreground process group and without cancellation. The process
starts inside `adminstate.WithInvocation`, which revalidates the component; the wait happens outside. The target
path is handed to the shell before a non-zero exit is reported.
**Rationale**: Ctrl+C belongs to the reviewer. Holding the administrative lock would block FR-028.

## R12. Second action in the list

**Decision**: `SelectSpec` gains an optional alternate action (key and label) and a label for Enter;
`present.SelectAction` returns the value and whether the alternate was used. `Select` keeps its signature.
**Rationale**: Domain-free (ADR-0020), and existing callers do not change.

## R13. Reuse of `start`

**Decision**: Move preconditions, bootstrap and first-run setup into `cli/setup_shared.go`, and split
`reporesolve.Resolve` into `Reference` (match, invoke, validate) and `Locate` (path or policy). `start` and backlog
keep calling `Resolve`.
**Rationale**: Review locates a different repository than the top-level one, and chooses the reviewer in between.

## R14. Prune

**Decision**: `work review prune` runs the existing link refresh over the reviews, limited to `scm.pull_request`
and to statuses that are not final, then deletes those whose status is final. The CLI composes the two;
`review.Prune` only reads saved statuses and deletes.
**Rationale**: An explicit command must not miss a pull request merged since the last check. `linkrefresh.Due`
already expresses "these keys, not final"; a zero freshness ignores the age of the last check.
**Alternatives**: Automatic deletion when the review list opens (deletes files the user did not ask about).
