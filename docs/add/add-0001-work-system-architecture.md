# ADD-0001: Work System Architecture

**Status:** Draft — target architecture for feature 009; implementation pending

**Date:** 2026-11-07

**Marketplace decisions:** ADR-0022–ADR-0030 govern the target distribution model and supersede the older decisions only in their declared scopes.

**Decisions governing unchanged behavior:** ADR-0000 (plugin execution), ADR-0002 (installation and registration), ADR-0003 (bootstrap), ADR-0004 (Starter collision), ADR-0005 (updates), ADR-0006 (runtime), ADR-0008 (signing), ADR-0009 (stack), ADR-0011 (convention resolution), ADR-0012 (component model and manifest), ADR-0013 (namespaces and persisted state), ADR-0014 (source vs. location separation), ADR-0015 (resolution policy), ADR-0016 (Repository Reference and Git endpoints), ADR-0019 (CLI surface), ADR-0020 (presentation boundary), and ADR-0021 (full-screen lifecycle).

**Requirements satisfied:** `docs/prd.md` — FR-1 through FR-83, NFR-1 through NFR-11. This document implements the requirements and decisions listed here; incompatibilities must be resolved in the PRD or in an ADR, never by silent design drift.

***

## 1. Component overview

The system has three process types:

* **Work core binary** — interprets commands, coordinates static and interactive presentation, maintains local state, and controls the lifecycle.
* **`git`** — tool invoked by the core for worktrees and branch resolution.
* **Plugin processes** — short-lived subprocesses, one per executable operation; the core never loads their code into its own process.

State lives in `~/.work/` (plugins, configuration, and the SQLite index) and in the workspace directory chosen by the user for each Work. The core creates only the worktree and `work-state.json`; any other file or directory may be incorporated by Importers, with no special meaning to the core.

***

## 2. Concrete stack

As defined by ADR-0009:

* **Language:** Go, as a single portable binary.
* **CLI:** Cobra.
* **Interactive presentation:** Bubble Tea and Lip Gloss behind the generic boundary defined in ADR-0020; Huh may be used internally for simple fields without defining the journey boundary.
* **Persistence:** `work-state.json` is the canonical snapshot for each Work; embedded SQLite with a pure-Go driver, under `~/.work/state/work.db`, is its global query projection.

***

## 3. Directory layout and core state

The workspace directory is chosen by the user on the first use that requires it to exist and is stored in configuration. The core may suggest a default path, but the location is not fixed and is not part of a Work's identity. Later configuration changes affect new Works and do not automatically move existing ones. The structure of each Work is:

```text
<workspace>/
  in-progress/<repo-name>_<branch-name>/
    worktree/
    work-state.json
  archived/<yyyymmdd>-<repo-name>_<branch-name>/
    work-state.json
    # the worktree was destroyed; Importer artifacts, if any, are preserved
  reviews/<repo-name>_<review-name>/
    worktree/          # detached HEAD on the pull request's head
    work-state.json
    # disposable: rebuilt or deleted, never archived (§15)
```

`work-state.json` is the canonical, self-contained snapshot of each Work. It contains the semantic sections `work`, `meta`, and `links` in a single physical file, plus the core's record of imported files (`imports`, ADR-0041):

```jsonc
{
  "schema": 6,
  "work": {
    "slug": "my-work",
    "status": "in-progress",
    "start_mode": "fork",
    "starter": "github-pull-request-starter",
    "branch": "feature/my-work",
    "base_branch": "main",
    "base_commit": "0123456789abcdef0123456789abcdef01234567",
    "branch_convention": "gitflow",
    "created_at": "2026-08-29T00:00:00Z",
    "last_accessed_at": "2026-08-29T00:00:00Z"
  },
  "meta": {
    "scm.pull_request.number": 212
  },
  "links": {
    "scm.pull_request": "https://github.com/example/project/pull/212"
  },
  "link_details": {
    "scm.pull_request": {
      "label": "#212",
      "status": { "text": "open", "tone": "success" },
      "checked_at": "2026-08-29T00:05:00Z"
    }
  },
  "imports": {
    "review/comments.md": {
      "importer": "github@acme/pr-comments",
      "registration_id": "0123456789abcdef0123456789abcdef",
      "sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
    }
  }
}
```

Schema 6 adds `start_mode: "review"` and, for reviews, `head_commit`. The area a Work lives in is derived from its start mode and status.

`work` contains only state governed and versioned by the core; plugins do not create or write its properties. `meta` contains extensible data published by components, and `links` contains first-class external relations. `branch_convention` is omitted in contribution mode. The resolved repository path from the Starter and the current checkout do not use an ambiguous persisted name; when a component needs to access the checkout, the core may expose the unambiguous `work:worktree_path` key as input.

Each link key has a single current value, and every publication is an upsert: the latest source wins, except that refresh never replaces a value set with `work link` (`pinned` in `link_details`). `link_details` holds what Linkers reported about a value and when; it is discarded when the value changes, and a key may hold only `checked_at` after a check that found nothing (ADR-0039). Operational provenance (`source_component`, `source_operation`, `recorded_at`) is kept by the core in the index, separate from the semantic key and value. The file is updated via temporary write and atomic rename. `work.db` is a projection/index for global queries such as listing and ordering; it can be rebuilt or reconciled from snapshots and is not the sole source of truth for a Work.

***

## 4. Plugin package and manifest

`plugin.json`, at the package root, statically describes executable components and declarative conventions:

```jsonc
{
  "name": "github-plugin",
  "version": "1.2.0",
  "components": [
    {
      "name": "github-pull-request-starter",
      "role": "starter",
      "pattern": "^https://github\\.com/[^/]+/[^/]+/pull/\\d+$",
      "entrypoint": "starter.py",
      "runtime": "python3"
    },
    {
      "name": "filesystem-repository-locator",
      "role": "repository-locator",
      "display_name": "Filesystem repositories",
      "description": "Finds local Git repositories in configured search roots",
      "accepts": ["git_fetch_urls", "name", "query"],
      "entrypoint": "locator.py",
      "runtime": "python3"
    },
    {
      "name": "github-pull-request-importer",
      "role": "importer",
      "on": [{
        "event": "start:finalized",
        "starters": ["github-pull-request-starter"]
      }],
      "manual": {
        "display_name": "Pull Request Context",
        "description": "Imports the artifacts associated with the pull request"
      },
      "inputs": ["link:scm.pull_request", "work:start_mode:optional"],
      "entrypoint": "importer.py",
      "runtime": "python3"
    },
    {
      "name": "github-pull-request-linker",
      "role": "linker",
      "key": "scm.pull_request",
      "discover": {
        "automatic": true,
        "on": [{ "event": "refresh:requested" }],
        "inputs": ["work:worktree_path", "work:branch", "work:base_commit:optional"]
      },
      "describe": {
        "pattern": "^https://github\\.com/[^/]+/[^/]+/pull/[0-9]+/?$"
      },
      "manual": {
        "display_name": "GitHub Pull Request",
        "description": "Links the Work to a GitHub pull request"
      },
      "entrypoint": "linker.py",
      "runtime": "python3"
    }
  ],
  "conventions": [
    {
      "name": "gitflow",
      "prefixes": ["feature/{slug}", "release/{slug}", "hotfix/{slug}"]
    }
  ]
}
```

The package remains the atomic unit for installation, update, enablement, and removal (ADR-0012). Under ADR-0024, package identity is the structured pair `(marketplace, plugin)` rendered as `plugin@marketplace`; component and convention identity adds the contribution name, rendered `plugin@marketplace/contribution`. Contributions with equal names remain distinct records. Optional marketplace display names never participate in identity. Source registration instances distinguish retained memory/private scope across namespace removal and reuse; public selectors stay unchanged. Bare contribution selection is allowed only when unambiguous; plugin selection always specifies its marketplace.

### 4.1 Validation by role

`role` is required and is the component's semantic discriminator.

| Role | Required | Allowed | Invalid |
| --- | --- | --- | --- |
| `starter` | `name`, `role`, `entrypoint` | `pattern`, `runtime` | `on`, `manual`, `inputs`, `key`, `discover` |
| `importer` | `name`, `role`, `entrypoint`, something that can run it: `on`, `manual`, `provides` or a reviewer of the package naming it | `on`, `manual`, `inputs`, `runtime`, `provides`, `pattern`, `into` | `key`, `discover`, `requires`, `optional` |
| `reviewer` | `name`, `role`, `entrypoint`, `display_name` | `runtime`, `description`, `requires`, `optional` | everything else |
| `linker` | `name`, `role`, `key`, `entrypoint`, at least one of `discover`, `describe` or `manual` | `discover`, `describe`, `manual`, `runtime` | `pattern` |
| `repository-locator` | `name`, `role`, `entrypoint`, non-empty `accepts` | `runtime`, `display_name`, `description` | `pattern`, `on`, `manual`, `inputs`, `key`, `discover` |

`importer.provides` is one public semantic key; `pattern` (RE2) requires it and exactly one non-optional `link:` input, whose value it matches; `into` is a clean folder relative to the Work, not under `worktree` and not the snapshot. A reviewer item is the name of an Importer in the same manifest or `{"capability": <public key>, "into"?: <folder>}`, listed at most once across `requires` and `optional`.

`repository-locator.accepts` contains only `git_fetch_urls`, `name`, and `query`. `path` is not accepted because its presence makes the core validate the path directly, without executing Locators. `conventions[]` remains outside `components[]`; its entry contains only `name` and `prefixes[]`. Incompatible fields make installation or update invalid. There is no `invocation`, `type`, `capabilities`, `hooks`, `priority`, `score`, or recommended position field.

### 4.2 Data namespaces and Semantic Conventions

`inputs[]` uses the grammar `<source>:<key>[:optional]`, where `source` is `work`, `meta`, or `link`. `work:<key>` accesses only the state surface exposed by the core; `meta:<key>` accesses extensible metadata; and `link:<key>` accesses a first-class external relation. The namespace is used for resolution and eligibility, but is not repeated in the projected payload.

Public `meta` and `link` keys follow Work Semantic Conventions: they define namespace, key, meaning, and value representation without forming a closed binary whitelist. Data without shared semantics uses a private namespace bound to the composed provider by ADR-0024. Manifest and subprocess self-relative private keys are expanded to the canonical provider scope for persistence and lookup, then projected using the declared input keys. The exact escaped grammar and ownership rules are in feature 009 contracts; neither homonymous providers nor distinct registration instances share private ownership. Public keys remain provider-independent. The key identifies the meaning of the data, not its producer: multiple Linkers may declare the same `key` without creating a namespace collision.

***

## 5. Marketplace distribution, installation, and registration

**Governing decisions:** ADR-0022 (catalog), ADR-0023 (snapshots/copies), ADR-0024 (identity), ADR-0025 (surface), ADR-0026 (removal), ADR-0027 (administration). Satisfies PRD FR-16–FR-21, FR-35, FR-40–FR-48, FR-65–FR-77, FR-81–FR-82.

```text
~/.work/
  plugins/<encoded-marketplace>/<encoded-plugin>/
    source/plugin.json
    source/<package-files>
    .install-meta.json
  config/work.json                    # source registrations and ordered policy
  state/registry.json                 # structured providers and owned declarations
  state/branch_conventions.json       # actual provider/registration-bound choices
  state/marketplace-catalogs.json      # fixed discovery metadata and capture references
  state/marketplace-snapshots/<hex>/   # local distribution bytes; never execution roots
  state/reference-package.json        # durable initialization/removal history
  state/administration.json           # current schema, stable/pending epoch
  state/administration/<id>/journal.json
  state/work.db                       # Work projection, not administrative storage
```

The distribution catalog has a published namespace, optional passive display name, and explicit entry names/relative package directories. Each package is self-contained and includes its static plugin manifest. Package paths cannot escape or overlap. Entire offers are validated without executing plugins; runtimes are checked when a selected package is installed. Catalog schemas, safe names, canonical digests, vectors, and source rules are defined by [feature 009 contracts](../../specs/009-marketplace-distribution/contracts/marketplace-catalog.md).

`marketplace` resolves typed Git/local/distribution providers. Git fixes the selected commit and recorded branch; local sources capture distributable content with pre/post content validation; the included provider reads binary resources. `marketplaceadmin` prepares registration, refresh, inspection, and whole-source removal plans. `pluginadmin` consumes resolved entries and owns installation, replacement, toggle, update, and removal policy. `plugininstall` validates/copies already resolved package content; no public service may publish arbitrary standalone sources or link new packages. CLI and manager callbacks share these services; presentation receives safe data and opaque identities, never Git/storage access.

Registering a source and its first fixed catalog is one publication. Repeating identical registration is a no-op, not refresh. Names come from validated catalogs; conflicting provenance and replacement of the included provider fail. Refresh changes discovery only. Local installation uses captured bytes; Git installation obtains the exact browsed commit if needed and fails without falling forward. Installed copies do not depend on source/capture availability for execution.

A package registration contains structured identity, actual source provenance, opaque version, package content digest, enablement, and provider-owned declarations. Components, conventions, private scope, policy, memory, subscription matching, dispatch, and revision baselines carry that identity throughout. Rendering the ID is not an identity parser or filesystem path. Genuine exclusive-contribution conflicts remain domain errors.

### 5.1 Administrative storage and services

Under ADR-0027 and ADR-0030, use one current strict administrative model with catalog state, source configuration, composed registry/memory and typed package addresses. The CLI is unreleased: earlier development formats, plugins and command behavior may break. Replace existing shapes directly; there are no dual readers, conversions, adoption paths, old-journal handlers or old-executable fences.

One administration lock protects finite publication. Journal order remains prepared → pending epoch → owned moves and JSON images → committed marker → stable epoch → cleanup. The finite image allowlist includes catalogs; move destinations use separately validated marketplace/plugin segments only. Current prepared recovery restores before-images and committed recovery completes after-images. Ordinary malformed/unsupported current state fails validation without conversion or deletion.

Publish complete local captures before referencing them. Capture/staging leases protect every in-flight plan from orphan collection; cleanup removes only unreferenced, unleased owned artifacts under administration. Slow capture, Git, runtime preparation, and user interaction happen outside the publication lock. Plans close idempotently after success, error, Back, or cancellation. Explicit update checks use temporary storage outside Work home and do not persist catalogs, leases, timestamps.

Pure reads accept matching stable epochs with at most three attempts; they never acquire locks, recover, bootstrap, open the Work database, create state, or perform network access. A valid explicit mutation performs recovery preflight, prepares outside the lock, then revalidates affected facts against current state. Independent changes merge; drift in reviewed source/targets/candidate/dependencies conflicts without expanding authorization.

Invocation validates composed provider revision/declarations/eligibility under administration and retains protection through subprocess completion. Administration is released before acquiring Work/branch locks; publication after execution revalidates current facts without lock inversion. Package copies, references, and catalog refresh do not alter role/IPC semantics.

### 5.2 Maintenance and removal

ADR-0023 preserves opaque-version inequality and immutable reviewed candidates. Update resolves one current revision per source/branch group from recorded actual provenance; all targets in that group use the same revision. Discovery freshness or absence does not redirect maintenance. Equal valid versions are unchanged; invalid content still fails. Explicit add from a fixed offer can reinstall changed bytes at the same version, preserving enablement with exact dependency review. Identical content is a no-op.

ADR-0026 governs removal. Plugin removal publishes the selected installation set and authorized dependencies without removing sources/siblings. Marketplace removal reviews its registration/catalog and every installed package from local inventory, including disabled and withdrawn entries, without contacting the source. Configuration, catalogs, copies, registry, and authorized policy withdrawal commit together. Works and convention memory are preserved. Relevant set/provenance drift conflicts; the namespace is reusable only after commitment, without historical reassociation.

### 5.3 Clean pre-release cutover

ADR-0030 realizes PRD FR-79: support one marketplace-only identity, source and storage contract. Delete standalone/link/embedded-mode publishing APIs, alias variants, compatibility selectors/readers/adapters, adoption/migration flows and compatibility-only fixtures. Update active callers/examples/tests directly to the intended design. Developer validation starts from fresh disposable homes; no reset tool or real-home deletion is authorized by this feature.

Preserving marketplace-created Works and source-bound remembered/private state across ordinary removal remains current product behavior. Source registration IDs distinguish replacement origins even when public names repeat; they are provenance, not a previous-format bridge. No prior development Work schema or identifier representation imposes a storage-preservation requirement.

***

## 6. Included offer, bootstrap, and official online publications

**Governing decisions:** ADR-0028 (included provider/default lifecycle), ADR-0029 (online offer), ADR-0022–ADR-0024 (common entry/copy/identity). Satisfies PRD FR-10, FR-24, FR-41, FR-78–FR-80.

The binary provides reserved marketplace `builtin`, initially offering `work-reference` with a fallback Starter, filesystem Locator, and freeform convention. The provider obtains its catalog/packages from embedded distribution resources; an extracted editable catalog or author-supplied field cannot redefine its authority. `builtin` is visible without initializing home and cannot be removed or replaced; individual installed plugins remain removable and toggleable.

Current lifecycle records initialized, policy_handled and removed. Source registration does not handle policy. Explicit policy choice, including empty, sets policy_handled in the same transaction; config-file existence is not intent. Required first setup seeds once only while policy remains unhandled.

The first command requiring genuinely fresh default setup resolves `work-reference@builtin` through the common entry/copy/registry transaction and initializes the qualified default policy once. Durable initialization, policy handling, and deliberate-removal history remain outside removable storage. Explicit add marks setup/policy handled without inserting Locators. Repair, reinstall, reads, catalog refresh, and new binary offers never reseed edited/empty policy or silently replace installed copies. Current disablement/removal is preserved; earlier development installations are outside the supported contract.

`work` is a separate online Git catalog with publication independent of Work releases. It is explicitly registered and follows normal branch/snapshot/refresh/update and whole-source removal. Its owner-confirmed publication origin is a release prerequisite, not an inferred URL or a reserved-name trust signal. No automatic online registration or resurrection occurs. The included provider's lifecycle does not confer protection against same-user file modification; installed copies share the existing trust boundary.

***

## 7. Starter resolution and Work creation

In `work start [source]`, the absence of `source` in an interactive terminal opens collection in the TUI; in non-interactive mode, it fails with actionable usage guidance. Once the value is obtained, specific Starters (`pattern` present and non-empty) are evaluated locally against the argument. A single match is used; multiple matches are chosen through the TUI; no match falls back to the single enabled fallback. Collision is prompted each time it occurs. The absence of a fallback produces an actionable error that instructs the user to enable or install a Starter.

The Starter receives:

```json
{ "arg": "https://github.com/example/project/pull/212" }
```

On success, it returns the data it managed to resolve. Core fields are explicit; integration data goes into `meta` and external relations into `links`:

```jsonc
{
  "repository": {
    "git_fetch_urls": [
      "https://github.com/example/project.git",
      "git@github.com:example/project.git"
    ],
    "name": "project"
  },
  "base_branch": "feature/source-branch",
  "start_modes": ["contribution", "fork"],
  "meta": { "scm.pull_request.number": 212 },
  "links": {
    "scm.pull_request": "https://github.com/example/project/pull/212"
  }
}
```

`repository` fields are independent and optional: `path` is a local path already resolved; `git_fetch_urls` are known Git endpoints for fetch; `name` is a known logical name, potentially ambiguous; and `query` is opaque text intended for local mechanisms. The response must contain `path` or information that makes at least one configured Locator eligible. The reference is transient: it is not automatically promoted to `work`, `meta`, or `links`.

Under ADR-0031 (PRD FR-84), the response may also contain `modes`, keyed by `new`, `contribution`, or `fork`, with links/meta overrides. The core validates base publication and every entry before materialization, retains the validated response through mode selection, shallowly overlays the selected maps, then binds the effective keys to the Starter provider/source instance and passes them to atomic creation. The modes map does not alter mode offers or persist. Unknown names and invalid mode output fail with `starter-response-invalid` (37), including invalid unselected entries. Detailed wire behavior is in `specs/010-link-improvements/contracts/starter-protocol.md`.

`review` is a further mode, offered only to `work review`: its entry in `modes` is complete rather than an override (§15), and `work start` ignores it.

The absence of `start_modes` means a new Work. When present, the core offers exactly the modes returned and persists the chosen mode in `work.start_mode`; when absent, it persists `new`. Branch convention is neither an input nor an output of the Starter. Failure of the chosen Starter subprocess or structurally invalid output fails `work start`; there is no `matched: false` result or equivalent.

### 7.1 Repository Resolution

The pipeline is:

```text
argument
  → Starter
  → Repository Reference
  → direct path validation or chain of Repository Locators
  → validated repo_path
  → normal Work creation
```

When `repository.path` exists, the core directly validates that the path exists, is accessible, and identifies a usable Git repository. An invalid path ends `work start`; Locators and the other fields are not fallback. When there is no `path`, the core walks the global Repository Resolution Policy in declared order. A Locator participates only if it still exists, its plugin is enabled, and at least one field from `accepts` is present in the reference.

The core projects to the subprocess only the accepted and present fields, plus the configured search roots:

```jsonc
{
  "repository": {
    "git_fetch_urls": ["https://github.com/example/project.git"],
    "name": "project"
  },
  "repository_roots": ["/home/user/src", "/home/user/projects"]
}
```

The Locator returns only candidates:

```json
{ "matches": [{ "repo_path": "/home/user/src/example/project" }] }
```

There is no `confidence`, `score`, `priority`, `winner`, or aggregation across Locators. `matches: []` continues to the next eligible Locator; process or protocol failure interrupts resolution; returned candidates are all validated and deduplicated by the core. One valid candidate completes resolution; multiple valid candidates are shown to the user and stop the chain. If all candidates from a Locator are invalid, resolution fails with diagnostics.

`git_fetch_urls` is not a universal canonical identity. Locators that support them compare fetch endpoints across all local remotes, not only `origin`, and prefer native Git operations to query URLs and their rewrites. The core does not assume equivalence between SSH, HTTPS, usernames, protocols, paths, or `.git` suffixes.

### 7.2 Policy, Locators, and search roots

The global configuration keeps the declarative policy and the search roots separate from the workspace root:

```jsonc
{
  "workspace": "/home/user/.workspaces",
  "repository_roots": ["/home/user/src", "/home/user/projects"],
  "repository_resolution": {
    "locators": ["work-reference@builtin/filesystem-repository-locator"]
  }
}
```

`work repository` provides a TUI for the same operations as the direct commands. `work repository policy list` shows the effective sequence, including unavailable references; `policy add`, `remove`, `move`, and `replace` modify it. `add` accepts optional positioning with `--before` or `--after`; `move` requires exactly one of them; `replace` replaces the full sequence. `work repository locator list` shows all installed Locators and their state. `work repository root list`, `add`, `remove`, and `replace` manage search roots. Removing from the policy leaves the component installed and enabled, only outside the strategy; disabling is a plugin state and atomically removes the provider’s policy references; enabling does not restore them (ADR-0036).

The official filesystem Locator searches only the configured roots, with depth limited by its own configuration. It does not use `workspace/in-progress` or `workspace/archived` as a repository catalog. It may use `name`, `query`, and `git_fetch_urls`, returns all matches, and does not depend on an external service.

***

## 8. Branch convention

Each enabled package contributes its `conventions[]` to the global catalog. Outside contribution mode, Work computes the repository identity, reuses the available convention stored in `branch_conventions.json`, or asks the user to choose one and persists it. It then presents its prefixes. `work convention` opens one alternate-screen picker with aligned convention, plugin, and current-state columns. Enter opens details, including for the current choice. The CLI supplies credential-safe installed provenance and literal provider-declared patterns; patterns appear only in scrollable details. Details initially focus Back and offer Use convention only for a replacement. Returning preserves picker focus and scroll. The CLI applies the accepted choice through the existing reviewed administration write, then publishes one simple success acknowledgement after terminal restoration (ADR-0011, PRD §7.7). `work convention show` and `work convention set <convention>` retain their direct-command inspection and replacement contracts. Identity uses, in this order, the `origin` URL, root commits, or the absolute path in a shallow clone without a remote.

Under ADR-0011, remembered choice and effective provider availability are separate
projections. Provider-qualified choices retain availability only through their actual enabled owner; homonymous conventions from another provider do not substitute. Unavailable memory stays
stored and visible with its reason until explicitly replaced; noninteractive start
returns convention-unknown, and interactive start asks for a replacement even when
only one remains. The shared setter revalidates the reviewed memory and provider
facts while merging unrelated identities. Existing Work conventions are unchanged.

Outside contribution mode, after interpolating the convention prefix with the chosen slug, the core validates the resulting branch name using Git's own rules. It also checks for collisions with existing local and remote branches before materializing the new branch/worktree. An invalid name or collision blocks creation and returns the flow to the choice that produced the name.

The core must prefer native Git operations for these checks, including `git check-ref-format --branch` for syntactic validity and ref queries to detect already existing names, rather than maintaining a parallel implementation of branch naming rules. In contribution mode this rule does not require the branch to be new, because the expected behavior is precisely to check out the branch resolved by the Starter.

***

## 9. Events, eligibility, and Linkers

Events are lifecycle identifiers defined by the core in the format `<command>:<event>`. Plugins subscribe to them, but do not create events. In v1, `start:finalized` occurs after the Work and its core state have been materialized.

`on[]` for Importers and `discover.on[]` for Linkers accept `event` and an optional `starters` filter; without a filter, the subscription applies to any Starter. ADR-0024 binds self-package names to their provider and explicit qualified references exactly; an unrelated ambiguous bare filter never matches arbitrary homonyms. Filters determine eligibility and are not passed to subprocesses.

Before starting a subprocess, the core checks: plugin enabled; operation available for the current activation; subscription and filter when activation is event-driven; and existence of all required inputs. Inputs use `work:<key>`, `link:<key>`, or `meta:<key>`, with `:optional` for acceptable absence. Optional inputs do not participate in eligibility and are omitted from input when absent. The core resolves the namespace, but projects only the requested key and its value into the payload.

Under ADR-0031 (PRD FR-85/FR-86), start eligibility first maps each automatic Linker's output key to its actual stored provider/source-instance key. Presence in the initial Work links silently excludes it before subscription diagnostics or input resolution. Linker decisions and projected inputs are computed once before that phase; subsequent publications cannot change that set. Importers still evaluate after Linkers, and manual association remains an explicit upsert. See `specs/010-link-improvements/contracts/linker-eligibility.md`.

A Linker declares a namespaced `key`. Multiple Linkers may produce the same key without this being a collision: they are alternative providers of the same semantic relation. `discover.automatic` allows discovery requested by Work; `discover.on[]` allows event-driven discovery, on `start:finalized` or `refresh:requested`; `describe`, with an optional URL `pattern`, lets the Linker report on a saved link. `manual` makes the Linker available in `work link`: after selection, the core collects a non-empty value, stores it as pinned and discards the previous description, without starting a subprocess.

A Linker receives up to 20 items in one run and answers them one by one (ADR-0039):

```json
{ "items": [ { "id": "1", "inputs": { "worktree_path": "/w/a", "branch": "feature/a" } },
             { "id": "2", "value": "https://github.com/o/r/pull/431", "may_replace": true, "inputs": {} } ] }
```

```json
{ "items": [ { "id": "1", "value": "https://github.com/o/r/pull/433", "label": "#433",
               "status": { "text": "open", "tone": "success" } },
             { "id": "2", "error": "HTTP 401" } ] }
```

An item without a value asks for discovery and one with a value for a description. An omitted item found nothing, which is not an error. A found value is upserted into `links[key]` with its provenance in the index; `may_replace` lets a description answer with a more recent link. The full contract is in `specs/011-link-descriptions/contracts/linker-protocol.md`.

**Refresh.** `work refresh` and open resume and archive lists publish `refresh:requested`. All items and inputs are fixed first, then at most four Linker processes run at once under one administrative lock, and each Work is saved under its own lock as soon as its Linkers finish. A link changed in the meantime is left alone. Refresh never runs Importers. A list rechecks only the keys it shows, when not final and older than `link_freshness`, and cancels on close.

***

## 10. Importers and staging

An Importer has the single domain operation `import`, activatable by `on`, `manual`, both, or by a review asking for it (§15). `manual` makes it available in `work import` for the current Work. Eligibility and inputs are identical between manual and event-driven activation.

The core creates a unique temporary directory for each execution and sends only the resolved inputs and `output_dir`:

```jsonc
{
  "inputs": {
    "scm.pull_request": "https://github.com/example/project/pull/212",
    "start_mode": "contribution"
  },
  "output_dir": "/tmp/work-import-01J..."
}
```

When a destination folder applies (`into`), the core first moves the output under it inside the staging directory, so the Importer is not told where its files go and every rule below applies to the placed tree.

After success, the core enumerates all produced content, computes destinations in the Work directory, and checks all collisions before modifying it. Without collisions, it incorporates the artifacts and removes the temporary directory. With collision or failure, it incorporates no artifact from that execution and removes the temporary directory. Staging is a data boundary, not a sandbox.

An existing file is a collision unless the snapshot's `imports` record attributes it to the running Importer (qualified name and source registration id) and its content still matches the recorded SHA-256. Such a file is replaced, or left alone when the new content is identical. Originals are kept as `.work-backup-*` siblings until the snapshot carrying the new record is written, which is the commit point; a failure or cancellation before it restores them. Directories are never recorded, and files an Importer no longer produces are kept (ADR-0041).

***

## 11. `start:finalized` order and execution contract

When publishing `start:finalized`, the core performs the phases:

```text
Starter resolved
  → `work`, links, and metadata from the Starter persisted atomically
  → subscribed and eligible Linkers
  → new links persisted
  → subscribed and eligible Importers
  → staging, collision validation, and incorporation
```

There is no guaranteed order among components of the same role within a phase. Importer eligibility is evaluated after Linkers, allowing consumption of newly discovered links.

Every executable component receives exactly one JSON on stdin, writes at most one structured JSON on stdout when its operation requires it, and uses exit code for success or failure. With `runtime`, the command is `<runtime> <entrypoint>`; without it, the entrypoint is a self-contained executable. The runtime is checked at installation time. The core does not depend on implicit state between invocations and never executes a component during discovery or installation for self-description.

In v1, the IPC protocol has no intermediate progress, heartbeat, or streaming status messages. During execution, the core may display a visual indicator containing the component and current operation, but the subprocess produces only the final result expected by the contract.

The core does not impose its own timeout on Starter, Importer, or Linker executions in v1. Explicit user cancellation or process termination can still interrupt the operation. Retry, latency, or external service unavailability policies belong to the component.

Automatic Linker or Importer failures are logged and shown as warnings, but do not roll back the Work already created. In manual commands, the failure is returned to the user without changing links or incorporating artifacts. Plugins never read or write `work-state.json` directly: they receive inputs and return outputs through IPC contracts; the core converts those contracts into the persisted snapshot.

***

## 12. Update, presentation, and integrity

`work status [work]` is a read-only operation. The core reads the canonical snapshot and presents identity, state, branch, applicable location — active worktree or archived directory — and persisted links; it does not execute extensions, does not trigger discovery, and does not update recent access, provenance, or link timestamps. Without a target, it resolves the Work associated with the current directory; if there is none, it fails with an actionable message.

The presentation uses the semantic key and the persisted value. Additional representation-specific behaviors — for example, offering navigation when a Semantic Convention defines a navigable value — may be added without changing the command's basic semantics.

`work plugin update --check [plugin...]` checks for updates without changing the checkout; without names, it checks all installed plugins. `work plugin update <plugin...>` and `work plugin update --all` change versions only through explicit action; `--check` and `--all` are mutually exclusive. `work plugin update` without a target opens the TUI selection. The update reads and validates the new manifest before changing the recorded version.

### 12.1 Discovery surface

As defined by ADR-0019, `work` without arguments does not open an interactive model. In an interactive terminal, the static renderer produces the `WORK` wordmark in terminal art, a tagline, and guidance for `work --help`, then exits 0. The wordmark distributes the theme accents in a gradient from the primary `#11A8CD` to the secondary `#8B7CF6` when capability and contrast allow; the renderer chooses a compact, escape-free `WORK` for narrow, colorless, or non-interactive terminals.

`work --help` uses the registered command tree as the single inventory and groups only the commands that are present by context: everyday/global, within a Work, administration, and setup/plumbing. Branding, usage, options, and groups are rendered by the same capability policy. The home does not maintain a second command list.

`work plugin`, `work repository`, and `work convention` remain interactive hubs. Repository/convention operations retain equivalent direct subcommands; their interactive save acknowledgements are concise. The plugin inventory manager shows current feedback within its session and one acknowledgment after normal exit, as specified by spec-008 FR-035–FR-039. `work resume`, `work archive`, `work import`, and `work link` use interactive presentation only for omitted values; explicit targets skip the corresponding selection, but not validations or confirmations. In non-interactive stdin, missing required values fail without opening interactive controls.

### 12.2 Interactive presentation boundary

As defined by ADR-0020, the CLI/application composes the journey and translates domain concepts into generic presentation specifications. It provides titles, descriptions, options, groups, repeatable and mutation-free validators, receipt formatters, and confirmation content. It also retains all operation over Work, Git, snapshot, projection, plugins, and configuration.

The presentation layer keeps only visual and input state: editing, cursor, filter, viewport, selection, confirmation, and step lifecycle. It does not receive Work DTOs or query domain or infrastructure. Options carry opaque values and presentation text; group meaning, identities, and consequences remain in the CLI.

As defined by ADR-0021, each journey runs as **one full-screen program** (alternate buffer) — a `present.Wizard` over ordered steps. The primitives implement a domain-free `stepModel`; the wizard composes the optional journey title, trail of accepted receipts, and current step body using the hierarchy in ADR-0038, and performs a full repaint on each frame. No step terminates the program: it reports a terminal state and the wizard drives the transition. Its state flow is:

```text
active --recoverable error--> active with the current error replaced
active --accepted-----------> status "completed"; wizard appends the receipt and advances
active --cancelled----------> status "cancelled"; wizard exits
```

In controls with confirmation, the sequence is `selection → confirmation → completed`; going back from confirmation returns to selection without mutating domain state, and cancellation ends the step. On exit, the primary buffer is restored automatically and the compact receipt trail is reprinted to the UI channel, ahead of the stable stdout lines — this reprint is what enters terminal history.

For looping administration hubs, the presentation session hosts successive wizards inside the same full-screen program, following ADR-0021's one-program-per-journey lifecycle. The CLI performs service work between prompts; the session retains terminal dimensions, theme, and accepted receipts across screens. Read results use a scrollable view that waits for Back before returning to the menu. Operation output is shown within the session and published to its configured streams after terminal restoration; retained history yields space to the active control.

Under ADR-0025 the plugin manager realizes the same domain-free boundary and single terminal
lifecycle through Installed and Marketplaces, with nested source/entry collections, source filters,
installed selection sets, and all-target actions. Display names retain visible namespaces; source details
show complete local installed/enabled totals. The twelve logical surfaces and every CLI/TUI
parity row are specified in feature 009 contracts. CLI callbacks supply inventory/details, prepare frozen candidates
and apply accepted service operations. The model owns cursor/filter/form/review
state and candidate cleanup across Back and asynchronous results. Dependency
authorization is separate from acceptance. Current status replaces prior feedback;
normal exit restores the primary buffer once and emits only its acknowledgment.
Start retains its wizard receipt behavior. Repository and convention managers show concise save acknowledgements after terminal restoration.

### 12.3 Geometry, theme, and capacity

Resume and archive share one two-line Work row with a fixed label and status column (under 65 columns it folds into the second line). The presentation layer takes the column as strings and a tone, and receives later changes as row updates that never move the cursor to another Work; rechecking and its cancellation belong to the CLI (ADR-0039; PRD FR-97).

The theme is semantic and injected into all renderers. `Primary` (`#11A8CD`) expresses titles, focus markers and active tabs; `Secondary` (`#8B7CF6`) carries secondary emphasis and branding; `Success`, `Warning`, and `Danger` remain their own tokens; body text uses the terminal foreground; light variants and constrained palettes preserve contrast. A non-empty `NO_COLOR`, `TERM=dumb`, and non-TTY writers disable color. Textual markers preserve meaning without color.

Under ADR-0038, shared presentation helpers supply headers, focused rows, muted footer separators and structured key hints to primitives and standalone managers. Every active model allocates content after measuring its header, status, wrapped hints and confirmation controls; a wizard also accounts for its journey title and visible receipt trail. Footer keys use terminal foreground and descriptions use `Muted`, wrapping only between complete hints. Below 16 terminal rows decorative gaps are removed; below 12 the footer rule is omitted too. Unfocused and focused options reserve the same indicator column; `[ ]`/`[x]` boxes have equal rendered width. Multiline entries move as complete units with one blank line between entries when space permits; single-line entries remain compact. Focused names use bold terminal foreground, metadata uses `Muted`, and the focused row carries a quiet `Focus` background tint on ANSI256 and true-color terminals. Warnings, errors and destructive emphasis keep their semantic colors. The fixed-width `❯ ` marker identifies focus without color. Resize recalculates viewport and cursor clamping. Secondary metadata is truncated before the primary identity. Measurement ignores styling sequences and accounts for displayed Unicode width.

### 12.4 Streams and diagnostics

Each session receives input and a UI writer explicitly from the CLI. Frames, contextual help, and human diagnostics are written to the configured stderr/UI channel. Stdout receives only the stable results defined in the command contracts.

Recoverable validations return a public message to the active control, without printing. Terminal errors rise structurally to the CLI/process boundary, which chooses exactly one renderer: interactive human or stable non-interactive. Category, token, code, and cause remain separate; the human form uses a summary and actionable hint, while technical chains appear only in explicit diagnostic mode.

### 12.5 Satisfaction and governing decisions

This section satisfies `docs/prd.md` FR-50 through FR-64, FR-76, FR-81–FR-83, and NFR-10 through NFR-11. ADR-0025 governs the marketplace surface and preserved manager experience. ADR-0019 governs the surface and discovery; ADR-0020 governs the presentation boundary and lifecycle; ADR-0021 governs the full-screen rendering structure (wizard per journey), replacing ADR-0020's inline-per-step session decision; ADR-0038 supersedes its top-ruler and focused-option presentation with shared hierarchy and responsive spacing; ADR-0009 continues to govern the stack. The historical F1/F2 contracts continue to record the behavior delivered in those slices, but conflicting presentation is replaced by `specs/003-terminal-ux-revamp/`.

The direct administrative API is:

```text
work plugin list [-m MARKETPLACE] [--available --json] [--json]
work plugin add PLUGIN@MARKETPLACE [--yes] [--remove-policy-references] [--json]
work plugin marketplace add SOURCE [--branch BRANCH] [--json]
work plugin marketplace list [--json]
work plugin marketplace upgrade [MARKETPLACE] [--json]
work plugin marketplace remove MARKETPLACE [--yes] [--remove-policy-references] [--json]
work plugin enable <PLUGIN...>
work plugin disable <PLUGIN...>
work plugin update
work plugin update --check [PLUGIN...]
work plugin update <PLUGIN...> [--yes] [--remove-policy-references]
work plugin update --all [--yes] [--remove-policy-references]
work plugin remove <PLUGIN...> [--yes] [--remove-policy-references] [--json]

work repository locator list
work repository policy list
work repository policy add <LOCATOR> [--before <LOCATOR> | --after <LOCATOR>]
work repository policy remove <LOCATOR...>
work repository policy move <LOCATOR> (--before <LOCATOR> | --after <LOCATOR>)
work repository policy replace <LOCATOR...>
work repository root list
work repository root add <PATH...>
work repository root remove <PATH...>
work repository root replace <PATH...>

work convention show
work convention set <CONVENTION>

work review <LINK> [--yes] [-- ARGS...]
work review resume | remove | prune
```

Read commands (`status`, `list`, `show`, and `plugin update --check`) accept `--json` and are pure. `--yes` confirms already determined impacts; it never chooses targets or values. There are no official aliases. The source of every plugin is explicitly chosen by the user and the installed reference is pinned; formal signing is deferred according to ADR-0008. ADR-0025 replaces the plugin grammar; ADR-0019 governs unchanged cross-cutting semantics. Plugin selectors are qualified or use an explicit marketplace flag, with no mixed forms. No compatibility selector or translation alias is part of the API.

Repository discovery presentation (ADR-0021, ADR-0036; PRD FR-47): a persistent repository manager owns tab and nested-screen state, while CLI callbacks load coherent administration snapshots and apply reviewed collection changes under the existing write transaction. Disabled providers are excluded from the interactive locator inventory. Details are informational. Search-order drafts and parent focus survive child-screen navigation; accepted mutations reload data and return to the originating tab.

## Agent authoring skills

Governing decisions: ADR-0032, ADR-0034, [ADR-0035](../adr/adr-0035-complete-skill-collection.md). Satisfies PRD FR-87–FR-91.

### Components and dependencies

`ai-skills` contains canonical text assets and an embedded inventory; it exposes Names/Tree/Digest. Deterministic catalog/manifest/semantic-convention/invocation descriptors originate in the domain validators/types and drive committed references and a pin. Domain packages never import the skill package, avoiding dependency cycles.

`internal/skillinstall` owns destination resolution, pure inspection, portable digest/marker classification, plan/apply and filesystem-local recovery. It uses portable lock/atomic-file helpers and owns no Work administrative state. `internal/cli/skills.go` validates flags, composes the service and renders results through existing CLI conventions; it never invokes bootstrap, mutation preflight or repository discovery.

## Data and flows

The command adapter accepts no skill operands and resolves the complete embedded inventory for one explicit vendor and local/user scope. Local resolution captures the initial current directory; user resolution uses the vendor's user root. Before calling the writable installer, both scopes use the existing confirmation control with every skill and resolved destination; non-interactive callers require `--yes`. Force authorization remains separate. The adapter does not inspect vendor executables or require a marketplace catalog. Status bypasses confirmation and writable helpers. ADR-0035 governs this interface.

See [data model](../../specs/010-agent-skills/data-model.md) for ownership/operation records and exact digest framing. [Installer contract](../../specs/010-agent-skills/contracts/skill-installation.md) defines preflight, ordered locking, stage/backup publication and recovery. [CLI contract](../../specs/010-agent-skills/contracts/cli-work-skills.md) defines scope, output and errors. Pure status observes coordination and tree identity around hashing with at most three attempts and never opens a writable helper.

## Delivery verification

[Guidance contract](../../specs/010-agent-skills/contracts/skill-content.md) separates parser, full discovery, selected installability and runtime behavior checks. Fault/restart/concurrency fixtures, generated-output/pin checks, three-OS matrix and actual agent dogfood realize FR-89–FR-91. This section adds no new product requirement.

## 14. Repository backlogs

Governed by ADR-0040; realizes PRD FR-100–FR-105.

| Component | Responsibility |
|---|---|
| `internal/reporesolve` | Source → Starter → Repository Reference → local candidates, shared by `start` and backlog |
| `internal/backlog` | Discovery, effective views, page retrieval and cursor binding, personalization |
| `internal/backlogstate` | Schema 1 document `state/repository_backlogs.json`, keyed by a digest of the repository identity |
| `internal/present` | Domain-free asynchronous browser built on the shared frame and theme |

The document is one more image of the administrative journal, so configuration writes are atomic and recoverable; a missing file means no personalization. Provider calls hold the administration lock only for the call itself, never while waiting for input. A continuation token carries a digest of repository, component revision, view, configuration and search text, and is rejected when any of them changes.

Command surface: `work backlog [repository]`; `work repository backlog provider list | view list|add|override|hide|show|remove|order|prefer | item list | config show | provider set | reset`.

## 15. Reviews and reviewers

Governed by ADR-0042 and ADR-0043; realizes PRD FR-106–FR-116. Wire and command detail is in `specs/013-pull-request-review/contracts/`.

| Component | Responsibility |
|---|---|
| `internal/review` | Find an area, fetch the pull request, create, rebuild, remove and prune; knows nothing of plugins or terminals |
| `internal/extension` (`Providers`, `Supplier`) | Decide which Importers can produce an item and produce it |
| `internal/ipc` (`StartInteractive`) | Start a component on the user's terminal |
| `internal/cli` | Order the steps and compose link refresh with prune |

**The area.** A review is a Work with `start_mode: "review"` under `reviews/`, identified by its pinned `scm.pull_request` link, one per link. Its Starter answers `modes.review` with `links`, `meta`, `repository`, `name`, `head_ref`, `head_branch` and `target_branch`. The repository is located by the usual policy; head and target are fetched by URL into private refs without moving any branch of the clone. The worktree is a detached HEAD; `base_branch` is the target, `base_commit` the merge base and `head_commit` the head. Fetching precedes any deletion, and a rebuild keeps the Work ID.

**Reviewer.** With one installed it is used, with several the user chooses each time, with none the area is only set up. It is chosen before anything is created. Required items are produced first, then optional ones: a missing required item fails with `review-context-missing` (75) and keeps the area, a missing optional one warns. Start subscriptions do not apply.

**Providing an item.** A named item is that Importer. A capability is any enabled Importer that `provides` it and whose `pattern` accepts the link, those with complete inputs first, then by qualified name, trying the next on failure. A link that a candidate lacks is looked for once, by the first enabled Linker with that key, `discover.automatic` and complete inputs.

**Session.** The reviewer runs in the area's folder with the terminal as its standard streams, without JSON, added environment or cancellation. The administrative lock covers its start only; the review lock, one per link and never waited for (`review-busy`, 76), covers rebuild, session, removal and prune. A non-zero exit is `reviewer-failed` (77). The terminal ends in the area's folder.

**Removal.** `review remove` and `review prune` delete the worktree, folder and index row, never a branch or the clone. Prune first checks the status of every pull request not known to be final, then deletes the reviews whose status is final. Reviews are not listed by `resume` or `archive`, and refresh describes their links without discovering new ones.
