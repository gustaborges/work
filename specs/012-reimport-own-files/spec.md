# Feature Specification: Re-import Own Files

**Feature Branch**: `feature/reimport-own-files`

**Created**: 2026-12-24

**Status**: Draft

**Input**: User description: "Let an Importer replace its own unchanged files when run again (GitHub issue #70). Keep it small; do not over-engineer."

**Authorities**: [Issue #70](https://github.com/gustaborges/work/issues/70); [PRD](../../docs/prd.md) FR-27–FR-29, FR-33, FR-35 (FR-28 is reworded by this feature); [spec 007](../007-on-demand-context/spec.md) for `work import`.

## Clarifications

### Session 2026-12-24

- Q: Where does the import record live? → A: In the Work snapshot, which becomes schema 5.
- Q: What identifies an Importer? → A: Marketplace registration, plugin and component name; not the version.
- Q: What happens to files no longer produced? → A: They are kept.
- Q: Can a run be forced over an edited file? → A: No; the user deletes or renames it and runs again.
- Q: When is the replaced count shown? → A: When it is above zero.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Refresh imported context (Priority: P1)

A developer imported context into a Work, the upstream content changed (for example, new review comments on a pull request), and they run the same Importer again. Work updates the files that Importer wrote and adds the new ones.

**Why this priority**: Today the second run is always refused, so imported context can never be updated.

**Independent Test**: Run an Importer, change what it produces, run it again, and check the files and the output.

**Acceptance Scenarios**:

1. **Given** a Work where an Importer wrote files that are unchanged since, **When** it runs again with new content, **Then** those files hold the new content and the output says how many files were replaced.
2. **Given** the same Work, **When** the new run also produces files that did not exist, **Then** they are added along with the replacements.
3. **Given** files written by an automatic import during `work start`, **When** the user runs `work import` with that Importer, **Then** they are replaceable like any other file it wrote.
4. **Given** the new run produces content identical to what is there, **When** it completes, **Then** it succeeds and reports no replaced files.

---

### User Story 2 - Edits and other sources stay protected (Priority: P1)

A developer who edited an imported file, or who has a file of their own at a path an Importer wants, never loses it.

**Why this priority**: Replacing files is only acceptable if it cannot destroy work. It ships together with Story 1.

**Independent Test**: Edit one imported file, run the Importer again, and check that the run is refused and no file in the Work changed.

**Acceptance Scenarios**:

1. **Given** the user edited one file an Importer wrote, **When** it runs again, **Then** the whole run is refused, the refusal names the file, and every file is as it was.
2. **Given** a file the user created, or one written by another Importer, **When** an Importer produces the same path, **Then** the run is refused.
3. **Given** a file imported before this feature, **When** an Importer produces the same path, **Then** the run is refused.
4. **Given** a run that replaced some files and then fails or is cancelled, **When** it ends, **Then** every replaced file has its previous content and every added file is gone.

### Edge Cases

- A file the Importer wrote earlier but no longer produces is kept, and stays replaceable if a later run produces it again.
- A file the Importer wrote and the user deleted is created again.
- A destination that does not exist is added and recorded even in a Work that has no record yet, unless another entry refuses the run.
- An existing file with no record is refused even when its content is identical to the new content.
- A file deleted and then written by another Importer belongs to that other Importer from then on.
- A recorded path that is now a directory, a symlink or anything other than a regular file is refused.
- Reserved paths (the worktree, the Work snapshot) and paths outside the Work stay refused.
- A file is edited while the Importer is running: ownership is judged at the moment of incorporation, so the run is refused.
- The Importer's plugin was updated between runs: it is still the same Importer. The same plugin name from a different, or removed and re-added, marketplace is not.
- Two paths that differ only in letter case have one owner: the last Importer to write either one. The other is treated as unrecorded, so it is refused.
- A run is killed mid-replacement: each original remains beside its destination as a backup file, and the next run does not overwrite what it finds.
- The Work is moved to another workspace location or archived and resumed: the record still applies.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: For each file an Importer successfully adds or replaces in a Work, Work MUST record its path, the Importer that wrote it and a fingerprint of its content. Both manual and automatic imports record.
- **FR-002**: An existing file MUST be replaced only if the record attributes it to the running Importer and its current content matches the recorded fingerprint. Every other existing file MUST be refused as before.
- **FR-003**: A run MUST remain all or nothing: one refused entry refuses the whole run, and a failure or cancellation restores every replaced file and removes every added one. If the process is killed or power is lost, no original content may be lost, but the Work may be left partly updated. The record MUST only reflect runs that succeeded.
- **FR-004**: An Importer's identity MUST be stable across updates of its plugin and MUST NOT carry over to a different marketplace registration.
- **FR-005**: A successful `work import` MUST say how many files were replaced whenever that number is not zero. Files whose content did not change are not counted as replaced or added.
- **FR-006**: A refusal MUST name the offending path and no content, and MUST distinguish a file changed since it was imported from one the Importer does not own.
- **FR-007**: Files no longer produced by a run MUST NOT be removed.
- **FR-008**: The record MUST be part of the Work snapshot, which becomes schema 5. Existing Works MUST remain readable; files they already hold have no record and stay protected.
- **FR-009**: Importers MUST NOT need any change to their contract to benefit, and MUST NOT be able to read or influence the record.
- **FR-010**: PRD FR-28 MUST be reworded so that the only permitted overwrite is an Importer replacing its own unchanged file, reported to the user.

### Key Entities

- **Import record**: Per Work. For each imported file: its path within the Work, the Importer that last wrote it, and a fingerprint of the content it wrote.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Running an Importer twice with new upstream content updates 100% of its unchanged files with no manual cleanup.
- **SC-002**: No file that the user created or edited, or that another source wrote, is ever changed by an import.
- **SC-003**: After any refused, failed or cancelled run, every file in the Work is byte-for-byte as before.
- **SC-004**: Every import that changes existing files says so in its output.

## Assumptions

- Removing files an Importer no longer produces is out of scope; keeping them is the safe default.
- There is no force or overwrite option. To accept new content over an edited file, the user deletes or renames it and runs again.
- Ownership is per file. Directories are merged as they are today.
- Only content is compared; a change to permissions or timestamps alone does not make a file "edited".
- The development stage allows replacing contracts outright, as long as existing Works stay readable.
