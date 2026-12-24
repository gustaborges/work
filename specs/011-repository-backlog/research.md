# Research — Repository Backlogs

Source: proposal in adjacent research directory; current core branch feature/backlog; adjacent marketplace `../../repo_work-cli-marketplace_feature-backlog/worktree` (revision aa7b18d, github v1.3.0). Three research tracks inspected core journey/presentation, contract/state and sibling distribution.

## R1 — Repository resolution
**Decision**: Extract a shared repository-only service and CLI journey from runStart. Preserve eager source resolution, Starter priority and collisions, guarded invocation, validated reference, ordered locator policy, path matching, non-TTY ambiguity, retryable versus fatal diagnostics. Resolve missing source via current Git root or prompt. Extend generic fallback to recognize Git endpoints rather than treating slash-containing URLs as paths.
**Rationale**: internal/cli/start.go (validatePath, locatorDeps, sourceInput, candidateSelectSpec), internal/starter, locator, reporef and gitx already implement these rules. Split repository root setup from workspace setup if needed; backlog never asks for workspace/branch conventions.
**Alternatives considered**: duplicating start resolution or invoking creation in dry-run mode would drift or collect irrelevant choices.

## R2 — Shared TUI
**Decision**: Domain-neutral asynchronous single-choice browser in internal/present using baseFrame, layout, geometry, session, theme and picker patterns. Domain adapter in internal/cli. Use grouped headings rather than SelectSpec.Grouped tabs; reuse underlying helpers. Explicit search mode, progress, load more, switching and retry. Restore alternate buffer before calling runStart.
**Rationale**: existing Picker is multi-select/review oriented; ADR-0021/0037/0038 and present boundary contract forbid domain coupling. frame.go, picker_view.go, theme/theme.go specify color, weights and height budgets.
**Alternatives considered**: separate renderer/new palette, multi-select repurposing, nested live start screen all conflict with the journey.

## R3 — Role and invocation
**Decision**: backlog-provider executable operation discriminator discover/list, bounded JSON, existing adminstate.WithInvocation selected revision guard, finite timeout and cancellation. No locks across user input, pages or start. Existing manifest runtime field remains installation-time runtime requirement.
**Rationale**: internal/plugin/manifest.go rules, internal/ipc/ipc.go 1 MiB cap and internal/ipc/contract.go descriptor; registry/projection/extension already dispatch enabled components. Separate expected provider outcomes from malformed transport.
**Alternatives considered**: tracker-specific core clients or unguarded subprocesses.

## R4 — Identity/state and reads
**Decision**: use exact repoidentity.Identify semantics (origin URL, root commits, canonical path) digested for storage, full pluginid.Ref + source registration ID, explicit dormant config inspection. Adminstate journal extends with repository_backlogs.json. Pure config reads never initialize; live reads may coordinate existing provider invocations without publishing domain state.
**Rationale**: ADR-0011, ADR-0024 and ADR-0027. Guard checks revision, registration protects continuity; digest avoids persisting credential-bearing origin strings. Atomic preference/config writes merge unrelated changes and recheck affected record.
**Alternatives considered**: path-keyed data, separate unlocked config, public-name-only ownership.

## R5 — Schema and paging
**Decision**: constrained schema subset with deterministic defaults and validation, provider-owned query semantics. Page default 50, maximum 100 (1 MiB cap still applies), cursor opaque and bound to query/revision, first-seen dedupe, detect cycles; 30-second call timeout, generation cancellation and explicit retry. Remote search restarts when query changes; local filter can load more.
**Rationale**: bounded memory per response and predictable protocol; no generic query parser or full JSON Schema dependency.
**Alternatives considered**: unbounded list, client-side filtering all remote pages, unrestricted schema evaluation.

## R6 — Distribution and sibling implementation
**Decision**: native separately managed github-issues@builtin with provider and issue Starter. gh invoked at runtime only. Fresh default initialization extends existing journal, older initialized homes see explicit catalog add, no automatic upgrade/reinstall. Preserve default removal intent including pre-bootstrap explicit removal. Keep existing reference locator policy intact. Sibling github@work can implement same role using existing Python helpers and issue Starter, with explicit version bump coordinated after core protocol is implemented.
**Rationale**: seed/embed.go, seed/marketplace.json, Makefile seed targets; internal/bootstrap/bootstrap.go and pluginadmin/install.go current reference-specific lifecycle. plugininstall.Prepare preflights declared runtimes; Python or gh runtime would break offline bootstrap. Sibling plugins/github/plugin.json and bin/github-issue-starter.py already use issue URL pattern and link. Distinct provider identities and ordinary Starter collision selection under ADR-0004. No build dependency on adjacent checkout.
**Alternatives considered**: embedding external Python script with required interpreter, adding gh as universal prerequisite, silently replacing existing reference copy.

## R7 — GitHub semantics
**Decision**: native gh API GraphQL connection pagination (stdin JSON query and variables), search with repository and issue-only constraints, assigned via authenticated viewer and unassigned via provider semantics. Cap/truncation and partial errors explicit. Require recognized github.com remote; if multiple distinct recognized repositories, report mapping required and permit repository config to explicitly select one. Starter verifies issue, rejects pull requests, returns repository reference and existing github.issue link.
**Rationale**: sibling _gh.py helper fetches pages unbounded in paginate; cannot use it for backlog. gh is optional and existing auth retained. Validate with fake gh and authenticated smoke test during implementation.
**Alternatives considered**: gh issue list --limit without stable continuation, --paginate full retrieval, arbitrary search text able to override repo scope.

## R8 — Command grammar and maintenance
**Decision**: daily root backlog [repository]; direct API under repository backlog to avoid reserved repository name collision. Read JSON with stable diagnostics, explicit config writes, confirm reset. Update authority docs before code; same PR review authoring prose, scaffolds and generated contracts/pin.
**Rationale**: ADR-0019, ADD §12, AGENTS.md, ai-skills fixtures/drift/contract tests. Role does not introduce a semantic key.
**Alternatives considered**: root backlog list subcommand (repo named list ambiguous), new query manager TUI, new MCP server.
