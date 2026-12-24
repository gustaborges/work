# ADR-0041: Importers replace their own unchanged files

**Status:** Proposed (accepted by approving the pull request that introduces it)

**Date:** 2026-12-24

**Related requirements:** PRD FR-28, FR-33, FR-35.

**Realized by:** ADD-0001 §3 and §10; spec-012 contracts.

**Amends:** ADR-0013 (snapshot contents).

## Context

Incorporation never overwrote a file, so running an Importer a second time was always refused and imported context could not be refreshed. Replacing files is acceptable only if it can never destroy something the user or another source wrote.

## Decision

- The Work snapshot records, per imported file, which Importer wrote it and the SHA-256 of what it wrote, in an `imports` object. The snapshot becomes schema 5.
- An Importer is identified by its qualified name `plugin@marketplace/name` plus the package's source registration id. Plugin updates keep ownership; a removed and re-added marketplace does not.
- A file is replaced only when the record for that exact path names the running Importer and the file's current content matches the recorded hash. Identical new content is a no-op. Every other existing file is refused, including an unrecorded file with identical content.
- Each original is renamed to a `.work-backup-*` sibling before the new file is created. Writing the snapshot is the commit point: a failure or cancellation before it restores the originals, and they are deleted, best effort, after it.
- Files an Importer no longer produces are kept, along with their record.
- The IPC contract does not change. Plugins can neither read nor influence the record.

## Alternatives considered

- A sidecar file or `work.db`: a second source of truth, or a projection that can be rebuilt without the record.
- Identity by qualified name only: a replacement source would inherit ownership. By revision: an update would lose it.
- Adopting identical unrecorded files: a file the user made by hand would become replaceable.
- Copying originals to the temporary directory: an extra copy that a reboot can lose.
- Removing files no longer produced, or a force option: further destructive behavior nobody asked for.

## Consequences

Existing Works stay readable, and the files they already hold have no record, so they stay protected. If the process is killed mid-replacement, the originals remain beside their destinations and the stale record makes the next run refuse; recovery is manual.
