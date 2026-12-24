# Feature Specification: Pull Request Review

**Feature Branch**: `feature/review`

**Created**: 2026-12-24

**Status**: Draft

**Input**: User description: "`work review <link>` — review a colleague's pull request from its link: one command sets up the area, brings the context the reviewer needs and opens the reviewer."

**Authorities**: the review proposal of 2026-12-24 (scope boundary); [PRD](../../docs/prd.md) FR-106–FR-116 (added by this feature); [spec 012](../012-reimport-own-files/spec.md) for repeated imports; [spec 011](../011-link-descriptions/spec.md) for link status.

## Clarifications

### Session 2026-12-24

Recommended answers accepted without asking, from the proposal's open points.

- Q: Do rebuilding and removing an area ask for confirmation? → A: Yes, both, with "No" as the default; `--yes` covers a rebuild in automation.
- Q: Is there an option to skip opening the reviewer (`--no-run`)? → A: No. Going to an existing area without opening it is `work review resume`.
- Q: What happens when a review starts while a reviewer is open on the same pull request? → A: It is refused at once; one lock per area covers rebuild, session, removal and prune.
- Q: How are the areas of merged pull requests deleted? → A: With `work review prune`, never automatically. It checks the pull requests first, and running it is the confirmation.
- Q: Which capabilities exist in the first version? → A: `scm.pull_request.comments` and `scm.pull_request.description`; an issue capability waits for an Importer that provides it.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Get a review area from a link (Priority: P1)

A developer is asked to review a colleague's pull request. They run one command with its link and land in a folder holding the pull request's code, without choosing a mode, a branch name or a base. Later they return to that folder from a list, start over when the pull request changed, or delete it.

**Why this priority**: Setting up the environment by hand is the first cost of every review, and everything else in this feature needs the area to exist. It is useful with no reviewer installed.

**Independent Test**: With a clone of the target repository and a Starter that supports review, run the command on a pull request link; check the folder, the code checked out, the list, starting over, and removal.

**Acceptance Scenarios**:

1. **Given** a local clone of the target repository, **When** the user runs `work review <link>`, **Then** a review area exists with the pull request's latest code checked out, no local branch was created, and the terminal is in the area's folder.
2. **Given** an area already exists for that pull request, **When** the user runs the command again and confirms, **Then** the area is rebuilt from the pull request's current code, nothing written there before remains, and it is still the same review in the list.
3. **Given** the same situation, **When** the user declines or cancels, **Then** the area is exactly as it was.
4. **Given** several review areas, **When** the user runs `work review resume` and presses Enter on one, **Then** the terminal moves to its folder and nothing is fetched, imported or opened.
5. **Given** that list, **When** the user presses `r` on a review, **Then** the result is the same as running `work review` with that pull request's link.
6. **Given** a review area with modified files, **When** the user runs `work review remove`, picks it and confirms, **Then** its code, folder and record are gone and nothing was archived.
7. **Given** a Starter that does not support review, **When** the user runs the command, **Then** it fails saying so, suggests updating the plugin, and creates nothing.
8. **Given** review areas exist, **When** the user runs `work resume` or `work archive`, **Then** no review is listed.

---

### User Story 2 - Open the reviewer with its context ready (Priority: P1)

The developer's review tool needs the pull request's description, its comments and its diffs. It declares what it needs, and Work finds who can produce each item, places the files where the tool asked, and opens the tool in the review area.

**Why this priority**: This is what turns the area into a one-command review and ends the copied scripts. It ships with Story 1 to deliver the whole flow, but builds on it.

**Independent Test**: Install a reviewer that requires and optionally requests items, plus importers that provide them; run the command and check which importers ran, where the files are, and that the tool opened with the terminal.

**Acceptance Scenarios**:

1. **Given** one installed reviewer whose required items can all be produced, **When** the user runs `work review <link>`, **Then** the files are in the folders the reviewer asked for and the reviewer opens in the area with the terminal.
2. **Given** a required item that cannot be produced, **When** the command runs, **Then** the reviewer does not open, the command says which item is missing and why, and the area stays so the user can retry.
3. **Given** an optional item that cannot be produced, **When** the command runs, **Then** the user gets a warning and the reviewer opens.
4. **Given** two reviewers are installed, **When** the user runs the command, **Then** they choose one every time before anything is created, unavailable ones are shown with the reason, and cancelling leaves nothing behind.
5. **Given** two importers offer the same item and the first fails, **When** the command runs, **Then** the second is tried.
6. **Given** an item needs a link the area does not have, **When** an installed Linker can find that link, **Then** the link is saved and the item is imported.
7. **Given** no reviewer is installed, **When** the user runs the command, **Then** the area is set up and no component runs after the Starter and Locators.
8. **Given** the reviewer closes, **Then** the terminal is in the area's folder.
9. **Given** arguments after `--`, **When** the reviewer opens, **Then** it receives them unchanged.

---

### User Story 3 - Prune merged reviews (Priority: P3)

One command deletes the review areas of merged pull requests, so the user does not pick them one by one.

**Why this priority**: It saves disk and clutter, but removal by hand already works after Story 1.

**Independent Test**: Give one area a merged status, one a closed status and one an open status, run `work review prune` and check which remain.

**Acceptance Scenarios**:

1. **Given** a review whose pull request was merged, even if Work had not noticed yet, **When** the user runs `work review prune`, **Then** the area is deleted, even with modified files, and the command says which reviews it removed.
2. **Given** a review whose pull request was closed without merging, **When** the same command runs, **Then** the area stays.
3. **Given** a merged review that is in use, or that holds the user's current directory, **When** the same command runs, **Then** it is left for another time.

### Edge Cases

- The pull request comes from a fork: the area uses the clone of the target repository, not one of the fork.
- The fetch fails (offline, no access, pull request branch deleted): nothing is created, and an existing area is untouched.
- The Starter's answer lacks a field that review needs: the command names the field and creates nothing.
- Two pull requests would get the same folder name (same number, homonymous repositories): each gets its own folder.
- The Starter gives no name for the folder: it is built from the branch and a short hash of the link.
- `work review <link>` runs while a reviewer is still open on the same pull request: it is refused at once and the area is untouched. The same goes for removal.
- Rebuilding is interrupted after the old content was deleted: the review stays listed and can be started over or removed.
- The user is inside the area being rebuilt or removed: the terminal ends in the area's folder, or in the workspace root after a removal.
- The clone the area came from no longer exists: removal still deletes the folder and the record.
- A pull request that was already merged is reviewed on purpose: it works, and the next `work review prune` removes it.
- The status of a pull request cannot be checked during a prune: the saved one is used, and the command reports the failure.
- There is nothing to prune: the command says so and succeeds.
- The pull request has no description or comments: the item still counts as produced, with empty content.
- The Importer that provides an item writes to a path it may not use: the item counts as failed, and nothing it wrote is kept.
- The reviewer exits with an error: the terminal is still in the area's folder and the command reports the failure.

## Requirements *(mandatory)*

### Functional Requirements

**Commands**

- **FR-001**: `work review <link>` MUST create the review area for a pull request, or rebuild the one that exists for it, and then open the reviewer. It MUST NOT ask for a start mode, convention, prefix, slug or base branch.
- **FR-002**: Arguments after `--` MUST reach the reviewer unchanged.
- **FR-003**: Rebuilding an existing area and removing one MUST be confirmed, with "No" as the default. `--yes` on `work review <link>` confirms a rebuild; without an interactive terminal and without it, a rebuild MUST be refused.
- **FR-004**: `work review resume` MUST list the review areas, most recently used first. Enter only moves the terminal to the area's folder and records the access. `r` acts as `work review` on that pull request.
- **FR-005**: Each row MUST show repository, title, pull request number and status, author, branch and last access. The branch stands in for a missing title, and a missing author is omitted.
- **FR-006**: The list MUST open with saved data and update the status in the background, under the same rules as the `work resume` list.
- **FR-007**: `work review remove` MUST let the user pick one review from the same list and delete its worktree, folder and record. A review is never archived.
- **FR-008**: `work review resume` and `work review remove` MUST fail without an interactive terminal. `work review` with no argument MUST show its help.

**The review area**

- **FR-009**: A review area MUST be a Work of its own kind, kept apart from active and archived Works, with the pull request's head checked out without a local branch. There is at most one per pull request.
- **FR-010**: `work status`, `work import` and `work refresh` MUST work in a review area. `work resume` and `work archive` MUST neither list nor accept one, and MUST point to the review commands when one is named.
- **FR-011**: A rebuild MUST keep the review's identity and discard everything else in the area. It MUST NOT delete anything before the new code has been obtained.
- **FR-012**: Work MUST record the target branch, the commit where the pull request diverged from it, and the head commit. Machine-readable `work status` MUST report them along with the link and the worktree, whatever started the reviewer.
- **FR-013**: Only one rebuild, review session or removal MAY act on an area at a time. Another MUST be refused at once, saying the review is in use.
- **FR-014**: Deleting an area MUST never touch anything outside it, nor any branch or the user's clone's checkout.

**Starter support**

- **FR-015**: A Starter MUST be able to offer review and describe it: the target repository, the head to fetch, the target branch, the pull request link, and optionally a folder name, the head branch, a title and an author. The Starter's input does not change.
- **FR-016**: A missing required field MUST fail the command, name the field and create nothing. A Starter that does not offer review MUST fail it with the suggestion to update the plugin.
- **FR-017**: `work start` MUST NOT offer review, and MUST behave as before with Starters that do.
- **FR-018**: Work MUST obtain the pull request's head and the target branch from the target repository before creating the area, reusing the user's existing access to it, and MUST leave no lasting reference to them in the clone's branches.

**Reviewers and their context**

- **FR-019**: A plugin MUST be able to provide a reviewer: an interactive component that lists what it requires and what is optional. Each item is a named capability, with an optional destination folder, or an Importer of the same plugin.
- **FR-020**: An Importer MUST be able to declare the capability it provides, which links it understands, and a default destination folder. An Importer that only serves reviewers or a capability needs no other activation.
- **FR-021**: During a review Work MUST run only what the chosen reviewer declares. Subscriptions to the start event do not apply.
- **FR-022**: For a capability, any installed and enabled Importer that provides it and understands the area's link may serve, without asking the user. Those whose inputs are present come first, in a stable order. When one fails, Work tries the next.
- **FR-023**: When an Importer needs a link the area does not have, Work MUST look for an enabled Linker for that link that can run with what the area has, save what it finds, and import. It MUST NOT chain further.
- **FR-024**: Files MUST go to the folder named by the reviewer; otherwise to the one named by the Importer, which also applies to `work import` and automatic imports; otherwise to the Importer's own paths. The Importer is not told which one applied, and the destination passes the same safety checks as any imported file.
- **FR-025**: A required item that cannot be produced MUST keep the reviewer closed, fail the command and leave the area. An optional one MUST only warn. Work does not inspect the content of what was produced.
- **FR-026**: With one reviewer installed Work MUST use it, and with none it MUST only set up the area. With several the user MUST choose each time, before anything is created, and the choice is never remembered. Without an interactive terminal, several reviewers MUST fail the command.
- **FR-027**: The reviewer MUST receive the terminal directly and run in the area's folder, from its installed copy, with no environment variables added by Work. When it exits, the terminal MUST be in the area's folder.
- **FR-028**: Other Work operations, including plugin administration, MUST NOT be blocked while a reviewer is open.

**Status and prune**

- **FR-029**: `work refresh` MUST include review areas. It MUST never replace the reviewed pull request's link, nor look for new links in a review.
- **FR-030**: `work review prune` MUST check the status of the reviewed pull requests, delete the areas of those that are merged, modified files included, and report each one. It asks for no confirmation and works without an interactive terminal. An area in use, or holding the user's current directory, MUST be skipped and reported. No other command deletes areas on its own.

**Contracts**

- **FR-031**: The first published capabilities MUST be `scm.pull_request.comments` and `scm.pull_request.description`, each with a documented file name and format that name no forge. To Work itself a capability name is opaque.
- **FR-032**: Existing Works MUST remain readable, and existing Starters and Importers MUST keep working in `work start`, `work import` and `work refresh` unchanged.
- **FR-033**: PRD, ADRs, architecture document and plugin authoring guidance MUST describe the feature.

### Key Entities

- **Review area**: A disposable Work for one pull request: its code, the imported context, whatever the reviewer writes, and the canonical snapshot. Identified by the pull request's link.
- **Reviewer**: A component that takes over the terminal to review an area, with its lists of required and optional items.
- **Capability**: A public name for a kind of content, together with its file names and format. Importers provide it and reviewers ask for it, without knowing each other.
- **Destination folder**: Where in the area an item's files go, chosen by the reviewer or, failing that, the Importer.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: From a pull request link, a developer reaches an open reviewer with its context in place using one command and, with a single reviewer and clone, no questions.
- **SC-002**: The review tool is installed once: zero copies of it in review areas.
- **SC-003**: Every failure before the area is created leaves no folder, branch or record behind, and every failure before a rebuild starts leaves the existing area unchanged.
- **SC-004**: A reviewer works with a different forge's plugin without any change to the reviewer or to Work.
- **SC-005**: No branch, commit or file outside the review areas is changed or deleted by any review command.
- **SC-006**: The review list appears without waiting for the network or a plugin.
- **SC-007**: After a successful `work review prune`, no area is left for a merged pull request, except those reported as skipped.

## Assumptions

- A review is disposable. Nothing written in the area is preserved, by design; what must last is published by the reviewer.
- Merged is the only status that Linkers mark as final for a pull request, so Work needs no notion of "merged" (existing Linker guidance).
- The title is refreshed only by a new review.
- The diffs are produced by the reviewer's own plugin, through an ordinary Importer named by the reviewer. If they depend on choices made inside the reviewer, the reviewer generates them; Work needs nothing for either.
- Updating the official GitHub plugin and the Prism plugin happens in their own repositories, after the core release they need.

### Out of Scope

- Triage, marking a review as done, comparing with the previous review, and statuses such as "changed since the review".
- Reviewing the user's own Works.
- Work stages (issue #69).
- Publishing comments to the pull request: the reviewer does it, not Work.
- A development mode that runs a plugin from a local folder.
- Forges other than GitHub in the official marketplace.
