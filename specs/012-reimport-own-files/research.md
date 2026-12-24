# Research: Re-import Own Files

## R1. Where the record lives

**Decision**: An `imports` object in `work-state.json`; schema 5.
**Rationale**: The snapshot is the Work's single source of truth (ADR-0013), moves with the Work and is
written atomically by the core under the Work lock. The decoder rejects unknown fields, so a schema bump
is the honest signal.
**Alternatives**: A sidecar file (second source of truth, another reserved name); `work.db` (a projection,
rebuildable from snapshots).

## R2. Importer identity

**Decision**: The qualified name `plugin@marketplace/name` plus the package's source registration id.
**Rationale**: Survives plugin updates (revision and version are excluded). A removed and re-added
marketplace gets a new registration id, matching how private keys are bound (PRD FR-35).
**Alternatives**: Qualified name only (a replacement source would inherit ownership); revision (an update
would lose ownership).

## R3. Ownership test

**Decision**: Replace only when the record for that exact relative path names this Importer and the file's
current SHA-256 equals the recorded one. Identical new content is a no-op. Everything else is refused,
including an unrecorded file with identical content.
**Alternatives**: Adopting identical unrecorded files (rejected by the user: a hand-made identical file
would become replaceable).

## R4. All or nothing with replacements

**Decision**: Before replacing, rename the original to a `.work-backup-*` sibling, then create the new
file exclusively at the destination. Rollback removes the new file and renames the original back. After
the snapshot is saved the originals are deleted.
**Rationale**: Same directory means no cross-device move, no extra copy, and the original keeps its mode
and identity. If the process is killed, the original is still on disk and the stale record makes the next
run refuse instead of overwrite. Recovery is manual; automatic recovery is out of scope.
The backup name is reserved with `os.CreateTemp` so the rename cannot hit an existing file. The new file
keeps the original's permission bits.
**Alternatives**: Copying originals to the temp directory (extra copy, lost on reboot).

## R5. Commit point

**Decision**: apply → remove stage → final cancellation check → write snapshot → delete originals.
A failed snapshot write rolls the files back. Deleting an original after the commit is best effort: a
leftover does not turn a committed import into a failure.

## R6. Files no longer produced

**Decision**: Keep them and keep their record.
**Alternatives**: Removing unchanged ones (a second destructive behavior nobody asked for).
