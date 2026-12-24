# Feature Specification: Link Descriptions and Refresh

**Feature Branch**: `feature/automatic-link-discovery-2` (both repositories)

**Created**: 2026-12-23

**Status**: Draft

**Input**: User description: "Show a Work's pull request (a short label such as `#433` plus a
status such as open, draft, merged or closed) in the resume and archive screens, without Work
knowing about any forge."

**Repositories**: `work` (core; this specification) and `work-cli-marketplace` (GitHub plugin).

## Overview

A link stays one URL. A Linker may additionally **describe** it with a short label and a status,
and Work displays what it is given. "Pull request" is only the meaning of a shared, forge-neutral
link key (`scm.pull_request`), so a GitHub Work and a GitLab Work look and behave the same way.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See and update where each pull request stands (Priority: P1)

A user runs `work refresh`. Work asks the installed Linkers to find missing pull requests and to
describe known ones, saves the answers, and prints one line per link showing what changed.

**Why this priority**: It produces the data every other story displays, and it is useful alone.

**Independent Test**: With two Works and a test Linker, run `work refresh`, then `work status`;
both show the label and status, and the report names what was found and what changed.

**Acceptance Scenarios**:

1. **Given** a Work whose branch has a pull request and no saved link, **When** `work refresh`
   runs, **Then** the link, label and status are saved and the line ends with `new`.
2. **Given** a saved link whose status changed from `open` to `merged`, **When** `work refresh`
   runs, **Then** the new status is saved and the line ends with `was open`.
3. **Given** twelve active Works served by one Linker, **When** `work refresh` runs, **Then** the
   Linker is started once, not twelve times.
4. **Given** one Work whose lookup fails, **When** `work refresh` runs, **Then** its saved values
   are kept and marked with their age, the others are saved, and the exit status is non-zero.
5. **Given** a refresh discovers a pull request, **When** it is saved, **Then** no Importer runs.
6. **Given** a saved pull request that was closed or merged and a newer one from the same branch,
   **When** `work refresh` runs, **Then** the newer one replaces it and the line ends with
   `was #<old> <status>`.
7. **Given** a link the user set with `work link`, **When** a newer pull request exists, **Then**
   the user's link is kept and only described.

---

### User Story 2 - Read pull request status in resume and archive (Priority: P2)

A user opens `work resume` or `work archive` and sees, for each Work, the pull request label and
status in the same place on both screens. The list appears immediately with saved values, and
stale values update in place while it is open.

**Why this priority**: This is the outcome the user asked for; it depends on Story 1's data.

**Independent Test**: With saved descriptions and a deliberately slow Linker, open each screen:
saved values render at once, and new values replace them without rows moving.

**Acceptance Scenarios**:

1. **Given** Works with saved descriptions, **When** either screen opens, **Then** each row shows
   two lines, a blank line separates Works, and label and status sit in one right-hand column
   that starts at the same position on both screens.
2. **Given** a Work with uncommitted changes, **When** archive opens, **Then** it leads the list
   and the warning sits on line 2 in the right-hand column, under the pull request.
3. **Given** an entry last checked more than the freshness period ago, **When** a list opens,
   **Then** it is rechecked in the background and the row updates in place.
4. **Given** an entry checked within the freshness period, or whose status is final, **When** a
   list opens, **Then** nothing is started for it.
5. **Given** an entry never checked, **When** a list opens, **Then** its cell shows `…` until a
   result arrives.
6. **Given** a background check is running, **When** the user selects or leaves, **Then** the
   unfinished run is cancelled without an error and finished results remain saved.
7. **Given** the archive list, **When** the user filters by `merged`, **Then** only Works whose
   displayed status contains it remain.
8. **Given** a focused Work with a link, **When** the user presses `o` on either list, **Then**
   its address opens in the browser and the list stays as it was.

---

### User Story 3 - Name a Work by path (Priority: P3)

A user types `work refresh .`, `work status .`, `work resume <path>` or `work archive .` instead
of copying a Work ID.

**Why this priority**: Convenience on top of commands that already work by ID.

**Independent Test**: From inside a Work, run each command with `.`; each acts on that Work only.

**Acceptance Scenarios**:

1. **Given** a path to a Work folder, its worktree, or anything inside either, **When** it is
   given as a Work argument, **Then** the command acts on that Work.
2. **Given** a folder outside every Work, such as the source clone, **When** it is given to
   `work refresh`, **Then** the command fails saying it is not inside a Work and refreshes
   nothing.
3. **Given** several arguments of which one is invalid, **When** `work refresh` runs, **Then**
   nothing is refreshed.

---

### User Story 4 - GitHub pull requests work out of the box (Priority: P2)

A user with the GitHub plugin gets pull request labels and statuses for their Works without
linking anything by hand, and is never shown an unrelated pull request.

**Why this priority**: Without a real Linker the screens stay empty; a wrong match is worse than
an empty one.

**Independent Test**: Run the GitHub Linker against recorded GitHub answers covering an open,
draft, merged and closed pull request, a branch with none, and a branch with no commits.

**Acceptance Scenarios**:

1. **Given** a Work branch with commits and a pull request whose head is exactly that branch in
   the repository the branch is pushed to, **When** refresh runs, **Then** it is linked.
2. **Given** a new branch with no commits of its own that tracks `origin/develop`, **When**
   refresh runs, **Then** no pull request is linked.
3. **Given** an old merged pull request from an earlier branch of the same name, **When** refresh
   runs for a new branch, **Then** it is not linked.
4. **Given** a Work started from a pull request URL, **When** it is refreshed, **Then** the link
   the Starter published is described, and replaced only by a newer pull request that carries a
   commit made on the Work's branch.

### Edge Cases

- **No Linker can refresh**: lists look as they do without descriptions; `work refresh` says
  there is nothing to refresh and succeeds.
- **A saved link no Linker recognizes** (for example a manual link to an unsupported forge): the
  URL is kept, the list cell is empty, and `work refresh` shows the URL.
- **`work link` replaces a link**: the old label and status are discarded; the new link counts as
  never checked.
- **A new pull request on the same branch**: it replaces a closed one at the next check. A
  merged one is final, so it is replaced only when the user runs `work refresh`. A link set with
  `work link` is never replaced.
- **Two Linkers return a value for the same missing key**: the first by qualified name wins, with
  a warning naming both.
- **A Work is archived while a check is running**: the result for it is discarded.
- **A reply names an item Work did not send, or carries invalid values** (empty label, unknown
  tone, control characters): the invalid part is rejected with a warning; it never reaches the
  screen.
- **A Work with a damaged snapshot**: refreshing all Works skips it with a note; naming it fails.
- **Narrow terminal** (under 65 columns): the pull request moves to line 2 on both screens.
- **Without color**: label and status words carry all meaning.

## Requirements *(mandatory)*

### Link descriptions

- **FR-001**: A link MUST remain a single URL value per key. A Linker MAY describe it with a
  label and a status made of free text, a tone (`neutral`, `info`, `success`, `warning`,
  `danger`) and an optional `final` flag.
- **FR-002**: Work MUST display labels and status text as given, use the tone only for color, and
  contain no rule specific to any forge, tracker or status word.
- **FR-003**: Label, status and the time of the last check MUST be saved with the Work, so
  archived Works keep their last known status. A check that finds nothing MUST also be recorded.
- **FR-004**: Changing a link's value MUST discard its saved description.
- **FR-005**: `scm.pull_request` MUST be the published key for a Work's pull request or merge
  request, and `scm.forked_pull_request` for the one a fork-mode Work was started from. They
  replace the `github.pull_request` keys, which are removed.

### Refresh

- **FR-006**: Work MUST send each Linker all of its items for a refresh together, at most 20 per
  run. An item without a value asks for discovery; an item with a value asks for a description.
  This MUST also be how discovery is requested at `work start`.
- **FR-007**: A reply that omits an item means nothing was found. A per-item error MUST keep that
  item's saved data and leave it due for another check. A failed run MUST affect only its items.
- **FR-008**: A Linker MUST receive, per item, only the inputs it declares.
- **FR-009**: Refresh MUST discover missing links, and MUST let the Linker that recognizes a
  saved link replace it with a more recent one. A value the user set with `work link` MUST never
  be replaced. `work start` discovery still skips known links (ADR-0031).
- **FR-010**: Refresh MUST never run Importers.
- **FR-011**: Refresh MUST happen only on `work refresh`, when the resume or archive list is
  open, and (discovery only, as today) at `work start`. There is no background service or timer.
- **FR-012**: `work refresh` with no argument MUST cover all active Works from any directory;
  there is no `--all` flag. It ignores the freshness period and `final`.
- **FR-013**: `work refresh` MUST report on standard output one line per saved link per Work
  (repository, slug, label, status, and `new`, `was <status>`, `was <label> <status>` for a
  replaced link, `not checked, last seen <age>` or nothing), one line for a Work with no link,
  and a summary. Progress and warnings go to standard
  error. It exits non-zero if any check failed, after saving the successes. It has no `--json`.
- **FR-014**: `work status` MUST show saved labels, statuses and check times in its human and
  `--json` forms, and MUST NOT run any plugin.

### Screens

- **FR-015**: Resume and archive MUST share one row layout: line 1 repository and slug with the
  link label and status; line 2 last-opened time and branch; a blank line between Works. Archive
  adds only the checkbox and the uncommitted-changes warning on line 2 of the right-hand column.
- **FR-016**: The right-hand column MUST start at the same position on both screens and MUST NOT
  move when results arrive.
- **FR-017**: A list MUST appear without waiting for any plugin, showing saved values.
- **FR-018**: While a list is open, Work MUST recheck listed links that are older than the
  freshness period (default 10 minutes) and not final, running at most four plugin processes at
  once, and cancel unfinished ones when the list closes.
- **FR-019**: Background failures MUST NOT interrupt the list or print over it.
- **FR-020**: Displayed status text MUST be searchable by the list filter.
- **FR-021**: Under 65 columns the label and status MUST move to line 2 on both screens.

- **FR-029**: On both lists `o` MUST open the focused row's link in the browser, only for
  `http` and `https` addresses, without closing the list. When it cannot, the list MUST say why,
  showing the whole address if no browser could be started.

### Adding a link

- **FR-030**: Interactive `work link` MUST name what is being linked (the Linker's display name)
  before the Linker itself, and confirm with that name and the value. This replaces the redacted
  `value supplied` receipt of spec 007.

### Targets and settings

- **FR-022**: `work refresh`, `status`, `resume` and `archive` MUST accept a Work ID or a path to
  a Work folder, its worktree or anything inside. An argument matching a Work ID is that ID.
- **FR-023**: For `work refresh`, any invalid argument (missing path, path outside a Work,
  archived Work, unreadable snapshot) MUST fail with a message that says which, before any
  refresh. `status`, `resume` and `archive` MUST keep their existing rules for a bad target
  (including archive's per-target note and continue), with a path treated as the Work it names.
- **FR-024**: A setting MUST list which link keys the screens show, in priority order, default
  `scm.pull_request`; a row shows the first listed key the Work has. The freshness period MUST be
  configurable.
- **FR-025**: Existing Works, without descriptions, MUST remain readable and usable.

### GitHub plugin

- **FR-026**: The GitHub Linker MUST link a discovered pull request only when the pull
  request's head is exactly the Work's branch in the repository that branch is pushed to, and
  the pull request contains at least one commit made on that branch since the Work was created.
  It MUST never infer the branch from the upstream.
- **FR-027**: The GitHub Linker MUST describe pull requests as `open`, `draft`, `merged` (final)
  or `closed`, labelled `#<number>`. Among pull requests that qualify, it MUST keep the most recent
  open one, or the most recent one when none is open.
- **FR-028**: The plugin MUST publish the neutral keys, and its importers and issue Linker MUST
  consume them.

### Key Entities

- **Link**: a key and one URL, belonging to a Work.
- **Link description**: label and status for a saved link; replaced by each successful check.
- **Check record**: when a key was last checked for a Work, whether or not anything was found.
- **Refresh item**: one Work and key in a request to a Linker.

## Success Criteria *(mandatory)*

- **SC-001**: With 20 saved Works, resume and archive appear no more slowly than before (within
  100 ms), whatever the Linkers are doing.
- **SC-002**: A refresh of up to 20 Works starts each participating Linker exactly once.
- **SC-003**: Opening a list twice within the freshness period starts no plugin the second time.
- **SC-004**: In every scenario of FR-026, no unrelated pull request is linked.
- **SC-005**: A second forge can be added by installing a plugin, with no change to Work.
- **SC-006**: No row changes position or height when background results arrive.

## Assumptions

- No backward compatibility is required for Linkers, manifests or keys: the old protocol is not
  detected or supported. Existing Works remain readable.
- `gh` or the public GitHub API provides pull request data; authentication stays the user's own.
- A detached process that finishes checks after a list closes is out of scope.
- A GitLab plugin is out of scope.
