# Research: Link Descriptions and Refresh

## R1. One batched Linker protocol

**Decision**: `{"items":[…]}` in and out, for refresh and for `start:finalized` (one item). The
single-value form is removed, with no detection of old Linkers.
**Rationale**: One code path; one process per Linker.
**Alternatives**: Keep the single form and add an optional bulk form — two paths to test and a
fallback that still needs N processes.

## R2. Manifest: `describe` and `refresh:requested`

**Decision**: Linkers may declare `describe: {pattern?, inputs?}`. Discovery on refresh is a
`discover.on` subscription to the new event `refresh:requested`. The event is rejected in an
Importer's `on`.
**Rationale**: Reuses subscriptions, `starters` filters and input grammar. `pattern` keeps
eligibility static, like Starter `pattern`. Rejecting it for Importers enforces FR-010 at
install time.

## R3. Which Linker answers

**Decision**: Send an item to every eligible Linker; among answers take the first by qualified
name; warn when two discover different values. An `error` from any of them, with no answer from
another, keeps the old data.
**Rationale**: Each Linker still runs once; no ordering dependency between processes.
**Alternative**: Offer items to Linkers one after another — serial, and a Linker might run twice.

## R4. Storage

**Decision**: Schema 4 adds `link_details`, keyed by the stored link key, holding `label`,
`status`, `checked_at`; an entry may hold only `checked_at`. Commit under the Work lock,
re-reading the snapshot: apply only if the link is still what was sent (or still absent).
Lists read each row's snapshot; no `work.db` change.
**Rationale**: Archived Works keep their state (FR-003); compare-before-write handles a
concurrent `work link`. Reading tens of small files is cheaper than the `git status` scan
archive already does.
**Alternatives**: Projection columns (not canonical, needs a migration); a separate cache file
(second source of truth).

## R5. `base_commit`

**Decision**: Record the full base tip in `work.base_commit` at creation and expose it as the
fact `work:base_commit`. Older Works have none; the input is optional.
**Rationale**: The GitHub rule needs "commits made on this branch". Against the *current* base,
a pull request merged with a merge commit would have none. Older Works fall back in the plugin
to the branch reflog, then the merge base.

## R6. Locking during refresh

**Decision**: Add `adminstate.WithInvocations`, which takes the administration lock once,
revalidates every selected component, and runs the callback; up to 4 processes run inside it and
each finished batch is committed under its Work lock. Background refresh waits at most 1 s for
the lock and otherwise skips silently.
**Rationale**: `WithInvocation` is exclusive, so per-process calls would serialize. It exists to
stop a plugin being replaced under a running process. `WithInvocation`'s contract says to finish
before taking a Work lock; the reason is deadlock, and no path takes a Work lock and then the
administration lock (publication revalidates with the lock-free `adminstate.Read`). A test pins
this.
**Consequence**: While a refresh runs, another terminal's plugin command or extension run waits
(up to 30 s, then `administration-busy`).

## R7. Live updates in the lists

**Decision**: The list specs accept a channel of row updates; the program owner forwards each
with `tea.Program.Send`. Closing the list cancels the context, kills running processes and waits
for the committer before the command continues.
**Rationale**: Works for both the wizard-hosted selector (resume) and the picker (archive)
without giving `present` any domain knowledge.
**Alternative**: Move resume onto the multi-select picker — a behaviour change nobody asked for.

## R8. Shared row layout and column

**Decision**: One renderer for both lists. The right column is 22 cells and starts at
`min(width, 88) - 22` (`pickerMaxWidth`); under 65 columns it folds into line 2.
**Rationale**: A position computed from width alone cannot move when results arrive and is the
same on both screens. 22 fits `! Uncommitted changes`.

## R9. Targets

**Decision**: Try the argument as a Work ID (`workcontext.ByID`); otherwise, if it names an
existing path, use `workcontext.Current(path)`.
**Rationale**: `Current` already walks up to the enclosing Work.

## R10. Settings

**Decision**: Optional `list_links` (array of public keys; absent means
`["scm.pull_request"]`, empty means none) and `link_freshness` (Go duration, default `"10m"`)
in `work.json`, schema unchanged. Edited by hand.
**Rationale**: `work.json` is the one user-editable file.

## R11. Failure code

**Decision**: New category `refresh-failed`, exit 67. Per-Linker problems are warnings using the
existing extension tokens with operation `refresh`.

## R12. GitHub queries

**Decision**: One `gh api graphql` request with aliases per run; without a usable `gh`, one REST
request per item.
**Rationale**: Uses the user's login; partial errors map back to items by alias. Unauthenticated
REST is limited to 60 requests an hour, so it is only a fallback.

## R13. Following the newest link

**Decision**: A description item may carry `may_replace`; the Linker answers with a newer link
when it has one. A value set with `work link` is marked `pinned` in the snapshot and is never
replaced. `final` stays: background refresh skips a final status, and `work refresh`, which
ignores it, picks up a later request.
**Rationale**: The core stays forge-agnostic: only the Linker knows what "newer" means. The mark
must be canonical, because index provenance is lost on a rebuild. Work continued after a merge is
rare enough to leave to the explicit command.
**Alternatives**: Replace only closed requests — misses work continued after a merge; decide in
the core from status words — puts forge knowledge in the core.
