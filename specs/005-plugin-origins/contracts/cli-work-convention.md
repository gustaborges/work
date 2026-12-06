# Contract: `work convention` (F4)

Authority: ADR-0011, ADR-0012, ADR-0019, ADD §8; research R13–R16.

## Scope note

Unlike `work plugin`/`work repository`, `work convention`'s interactive hub is
**not deferred** in this slice — FR-030 and ADR-0011 require it, and the
spec's Out of Scope section names only `work plugin`'s hub as pushed to F7.
This is the first genuinely interactive hub this codebase ships.

## Repository identity resolution (shared by every subcommand and the hub)

Direct `show` and `set` work from any clone without an enclosing Work. The
interactive hub first checks for a valid enclosing Work as described below,
then every form discovers the git repository rooted at (or above) the
current working directory (`gitx.DiscoverRepoRoot`, `git rev-parse
--show-toplevel`) and computes its identity key (ADR-0011, three layers —
`data-model.md` §9). Outside a git repository, direct commands (and the hub
after successful Work membership validation) fail with:

```text
error: usage: not inside a git repository; run from any clone
```

(exit 2, `usage` — this is a client-context error, not a new category).

## `work convention show [--json]`

Read-only (FR-028): does not create, persist, or otherwise touch a
memoized choice, recent access, or any other state — including the case
where none exists yet.

### Output (stdout, text)

```text
work: convention <name>
```

or, when nothing is memoized for this repository's identity yet:

```text
work: convention not set
```

### Output (`--json`)

```jsonc
{ "identity": "<repository identity key>", "convention": "gitflow" }
```

or `{ "identity": "<key>", "convention": null }` when unset.

### Exit codes

| Code | Token | Condition |
|---|---|---|
| 0 | — | Always (a repository with no memoized choice is not an error) |
| 2 | `usage` | Not inside a git repository |

## `work convention set <CONVENTION>`

Mutation. Replaces the memoized choice for this repository's identity,
independent of which clone the command runs from (FR-027).

### Behaviour

1. Resolve repository identity (as above).
2. Look up `CONVENTION` in the enabled catalog (`registry.Conventions`,
   loaded across every installed package). If not found: fail, persisting
   nothing (`convention-unknown`, exit 38).
3. Persist `{identity, CONVENTION}` into `~/.work/state/
   branch_conventions.json` (`internal/repoconv.Set`), overwriting any
   existing entry for this identity.

### Output (stdout, success)

```text
work: convention set to <name>
```

### Exit codes

| Code | Token | Condition |
|---|---|---|
| 0 | — | Set |
| 2 | `usage` | Not inside a git repository; missing `CONVENTION` argument |
| 38 | `convention-unknown` | `CONVENTION` is not currently enabled |

## `work convention` (no subcommand)

### Interactive terminal

After argument, flag, and noninteractive usage checks, first require a valid
enclosing Work via read-only canonical snapshot discovery, before administration
reads, Git validation, or terminal initialization. Worktree, nested, and symlinked
directory paths are supported, without an active-only restriction. No Work gives
`target-not-found` (exit 21): “No Work found for the current directory.”
An invalid enclosing snapshot retains `snapshot-unreadable` (exit 25). Both
failures leave state untouched and never initialize the terminal interface.

The [Convention Administration contract](../../008-sustainable-operation/contracts/cli-work-convention.md)
defines the picker and review behavior. The picker marks the current choice and
opens details for the selected convention. Confirming **Use convention** saves
the choice, restores the terminal, and prints the themed success mark followed
by `Changes saved successfully.` exactly once. Esc at the picker exits normally
without a receipt. Ctrl+C returns `cancelled` (exit 20).

### Non-interactive

Fails exactly like `work start` with a missing required argument in
non-interactive mode — an actionable usage error, never a silently-opened
hub:

```text
error: usage: run `work convention show` or `work convention set <convention>`; see `work --help`
```

(exit 2, `usage`).

## Contract tests (tests/integration/convention_show_set.txtar, PTY convention_hub_test.go)

| Case | Command | Expect |
|---|---|---|
| show, unset | `work convention show [--json]` in a fresh repo | exit 0; "not set" / `convention: null` |
| show, set | after a fork-mode `work start` memoized a choice | exit 0; the memoized name, from a second clone too |
| set, unknown | `work convention set nope` | exit 38, nothing persisted |
| set, ok | `work convention set gitflow` (enabled) | exit 0; `show` from any clone now reports it |
| outside a repo | any subcommand run from a non-git directory | exit 2, no hub, no crash |
| hub, interactive | `work convention` (PTY, inside a valid Work checkout with 2+ conventions) | picker marks current choice, **Use convention** saves the reviewed replacement, and one `Changes saved successfully.` acknowledgement follows terminal restoration |
| hub, non-interactive | `work convention` (no TTY) | exit 2, no selector opened |
