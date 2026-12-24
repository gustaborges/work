# Feature Specification: Repository Backlogs

**Feature Branch**: `feature/backlog`

**Created**: 2026-12-23

**Status**: Draft

**Input**: Repository backlog proposal in sibling research directory (`../research/backlog-proposal.md` relative to worktree), with existing TUI visual patterns and companion marketplace worktree.

## Clarifications

### Session 2026-12-23

- Q: What happens with no repository argument? → A: Use the current Git repository when present, otherwise prompt interactively; automation requires an explicit source or current repository.
- Q: How does the included integration reach existing installations? → A: Fresh default setup includes a separately managed GitHub Issues package; existing installations opt in explicitly, and upgrades/removal intent remain intact.
- Q: How are advanced settings reached? → A: Direct repository backlog commands, with inspectable generic schemas and explicit mutations.
- Q: How does local search load additional pages when no rows match? → A: Explicit load-more control remains available while a continuation exists.
- Q: How should unavailable references be treated? → A: Retain saved references with their registration identity, skip unavailable choices, and clear repository customization and preferences on explicit reset.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Find and start repository work (Priority: P1)

A developer opens a repository backlog, chooses an available view, browses ordered items, and starts one through the normal creation journey.

**Why this priority**: This is the daily discovery-to-work journey.

**Independent Test**: Install and enable a fixture provider and matching Starter, resolve a local clone, choose a view and item, confirm or cancel the ordinary start journey.

**Acceptance Scenarios**:

1. **Given** a name, path or URL accepted by start, **When** opening its backlog, **Then** the same repository selection rules apply, including explicit selection between matching clones.
2. **Given** multiple views, **When** first opening the backlog, **Then** the grouped view picker opens unless an eligible remembered or preferred view exists.
3. **Given** a view with items, **When** navigating and selecting an item, **Then** the active view remains visible and its URL enters the ordinary start journey with normal Starter, repository, mode, branch, confirmation and context behavior.
4. **Given** either picker or the start journey, **When** cancelling before materialization, **Then** no Work or branch is created.
5. **Given** an applicable authenticated GitHub repository on a fresh installation, **When** opening the backlog, **Then** Open issues, Assigned to me and Unassigned issues are available without query setup, and selected issue URLs can be started.

### User Story 2 - Browse large or partially available backlogs (Priority: P1)

A developer navigates large backlogs, searches, changes views and recovers from service errors while keeping the existing terminal experience.

**Why this priority**: Real backlogs change and can exceed one page.

**Independent Test**: Use two fixture providers, a multi-page result set, a failed continuation and both search capabilities.

**Acceptance Scenarios**:

1. **Given** a multi-page ordered view, **When** nearing the end, **Then** another bounded page loads while existing rows remain navigable and the focused identity is retained.
2. **Given** a provider supports search, **When** typing a query, **Then** results reflect that query across pages. For unsupported search, the loaded-item filter is identified and further pages can be requested.
3. **Given** a failed continuation, **When** retrying, **Then** previous rows remain and successful results append in first-seen provider order.
4. **Given** a slow request, **When** changing a view, refreshing or changing remote search, **Then** obsolete responses cannot replace the current results.
5. **Given** a failing provider and a successful provider, **When** discovering views, **Then** successful views remain usable and failure is discoverable. Empty results allow refresh and view changes.
6. **Given** small terminals and reduced color profiles, **When** resizing or navigating, **Then** the existing hierarchy and key controls remain legible and complete.

### User Story 3 - Personalize repository views (Priority: P2)

A developer configures provider-specific queries and repository settings through direct commands, choosing the views that suit a repository.

**Why this priority**: Different repositories use different prioritization and project mappings.

**Independent Test**: In one repository, add a view, override a preset, hide another, reorder, choose a preference and reset; reopen in another clone and check isolation from another repository.

**Acceptance Scenarios**:

1. **Given** an applicable provider with a schema, **When** inspecting its settings and submitting valid settings, **Then** custom views and overrides become available without plugin development.
2. **Given** a preferred view and last-used view, **When** setting the preference, **Then** the next opening uses that choice; subsequent selections remember their own choice.
3. **Given** a removed, disabled or changed provider/view, **When** reopening the backlog, **Then** unavailable preferences fall back and saved settings remain inspectable, without reassignment to a different registration.
4. **Given** custom settings, **When** resetting, **Then** current presets return, including newly introduced presets, and the repository's preferences are cleared.
5. **Given** invalid configuration or concurrent edits, **When** saving, **Then** valid existing settings are preserved and errors are actionable.

### User Story 4 - Integrate a provider and consume views programmatically (Priority: P2)

A plugin author supplies repository-specific views and ordered items, and an automation consumer discovers and retrieves them without opening a terminal picker.

**Why this priority**: Multiple tracker integrations and future agent interfaces depend on a common contract.

**Independent Test**: Register a non-GitHub fixture provider with settings, discovery, ordered pages and its own Starter. Retrieve views and pages via read-only commands and then browse it.

**Acceptance Scenarios**:

1. **Given** two applicable enabled components (including ones with equal names in different marketplaces), **When** discovering, **Then** both appear with stable distinct identities.
2. **Given** a repository and view identity, **When** requesting a bounded page programmatically, **Then** results and continuation information are machine-readable, with no selection preference change.
3. **Given** malformed output, unavailable runtime or invalid continuation, **When** invoking the provider, **Then** Work reports the failure without treating it as an empty successful list.
4. **Given** an existing installation without GitHub or a deliberately disabled/removed integration, **When** upgrading, **Then** normal plugin lifecycle and explicit update choices remain effective.

### Edge Cases

- Missing source outside a repository prompts interactively and fails with usage guidance for automation.
- No enabled, applicable, visible or successfully discovered views yields distinct actionable states.
- Repeated identities retain their first occurrence; repeated or non-progressing cursors cannot cause endless automatic requests.
- Empty first or continuation pages are valid if the cursor progresses; empty search preserves controls.
- Stale settings, unavailable preferred views and source re-registration do not redirect stored choices across owners.
- Authentication or network failure, missing optional helper and failed subprocess remain provider-local. Offline local creation and bootstrap remain available.
- Untrusted titles, metadata, remote URLs and diagnostics cannot inject terminal control sequences or disclose credentials in ordinary output.
- Cancelling, interruption, narrow screens, non-TTY and color-disabled streams follow existing Work conventions.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Work MUST expose `work backlog [repository]` and share start's repository resolution up to selection, with no unrelated creation choices while browsing.
- **FR-002**: Work MUST discover all enabled, applicable Backlog Provider components for the selected repository with local path, name and available Git fetch URLs; discovery MUST avoid fetching each view's item list.
- **FR-003**: Discovery MUST distinguish non-applicability, authentication, invalid configuration, execution failure, hidden/absent views and successful views; one failure MUST preserve other providers' results.
- **FR-004**: View identity MUST bind registered provider component and view ID to source-instance continuity. Group by provider and execute one view at a time.
- **FR-005**: Eligible last-used view wins over preferred view, then sole available view, then picker. Explicit preference also sets last-used; view selection persists by repository identity.
- **FR-006**: Item selection MUST hand the exact validated start URL to the existing start journey; all existing confirmation, repository choice, mode, context and materialization rules apply. Browsing/cancellation creates no Work or branch.
- **FR-007**: The two browsing screens MUST reuse shared TUI patterns (ADR-0021, ADR-0037, ADR-0038): Primary titles/focus/active view emphasis, bold terminal-foreground focused names, muted metadata, supported quiet focus tint, muted separator, foreground keys and muted descriptions, measured wrapping and height, compact single-line rows, no top ruler, textual focus under reduced/no color.
- **FR-008**: Items MUST display identifiers and titles, with active view and optional minimal metadata, search, navigation, start, view change, refresh/retry and back controls. Loading and empty screens MUST retain available controls.
- **FR-009**: Providers MUST supply bounded cursor-based pages, stable item identity, title and start URL in meaningful native order. Work MUST preserve first-seen order, deduplicate repeated identities and stop on exhaustion or invalid/non-progressing continuation.
- **FR-010**: Work MUST progressively load pages near the end or on explicit request while remaining navigable, preserving focus and rows; failed continuations permit retry of that page.
- **FR-011**: Providers MUST declare remote text-search support. Remote search resets the cursor chain and is applied before pagination; otherwise filter loaded rows in original order with visible scope and a way to load more.
- **FR-012**: Refresh, view change, remote search and exit MUST cancel or invalidate obsolete requests; late results cannot mutate active state.
- **FR-013**: Include GitHub Issues through builtin distribution with open, assigned to me and unassigned views derived from recognized remotes, existing gh authentication and a compatible issue Starter.
- **FR-014**: Missing gh/auth/network MUST report actionable diagnostics and preserve offline bootstrap and ordinary local start. Installed providers follow existing enable/remove/update rules.
- **FR-015**: Providers MUST be able to declare repository and view configuration schemas/defaults. Work MUST validate generic shape and delegate service-specific interpretation to providers. Credentials remain with provider authentication.
- **FR-016**: Repository-specific settings MUST support adding custom views, overriding preset titles and query settings, hiding presets, reordering visible views, choosing a preference and resetting to current defaults.
- **FR-017**: Store overrides/additions independently of presets; preserve dormant configuration, expose it for inspection and prevent automatic rebinding across registration lifetimes. Reuse repository identity across clones and consistent atomic administrative updates.
- **FR-018**: Expose presentation-independent repository resolution, discovery, effective views, page retrieval, configuration inspection, validation and mutation. Direct non-interactive commands MUST support machine-readable reads and explicit writes, with existing error/confirmation conventions.
- **FR-019**: Read-only programmatic operations MUST leave configuration, preference, registry, Work and branch state unchanged, with no automatic bootstrap; live invocation may use administrative coordination, while saved configuration inspection is pure. Only interactive browsing may remember selection.
- **FR-020**: Backlog role MUST obey enabled-component registration, guarded bounded invocation, deterministic validation and existing plugin contract ownership, with provider-local failures and safe display data.
- **FR-021**: Delivery MUST demonstrate a second provider via fixture, multiple providers, real GitHub smoke test, shared-start compatibility, pagination/search/cancellation failures, configuration concurrency and TUI visual/PTY regression tests across supported profiles and platforms.
- **FR-022**: Before implementation reconcile PRD, ADRs, ADD, CLI grammar and distribution. Update plugin-builder documentation/templates/fixtures with role and IPC changes, generate references, review differences and explicitly re-pin; CI verification remains read-only.

### Key Entities

- **Repository** — resolved local clone and stable repository identity shared across clones.
- **Backlog Provider** — enabled registered component with applicability, configuration capabilities and view definitions.
- **View** — stable provider-scoped ID, display title, effective query configuration and search capability.
- **Item** — provider-local identity, title, start URL and optional display metadata.
- **Page** — ordered bounded items and opaque continuation scoped to a query.
- **Repository personalization** — owner-bound repository settings, preset overrides, additions, order, hidden IDs, preferred and remembered view.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: For each of name/path/URL and ambiguous-clone cases, backlog selects the same repository as start; each selected item enters the ordinary URL journey.
- **SC-002**: Three builtin GitHub views work without query setup for an authenticated user; a second fixture provider offers independent views.
- **SC-003**: Across three or more pages, repeated IDs appear once in first-seen order, with focus retained, both search modes demonstrated, failed page retry and stale-response isolation.
- **SC-004**: All six personalization operations survive reopening across clones; an unrelated repository and a newly registered provider cannot inherit them.
- **SC-005**: Across tested terminal widths, heights and color profiles, all supported controls remain reachable and the established shared visual hierarchy is retained.
- **SC-006**: Every tested cancellation before confirmation and read-only operation creates zero Work records or branches; read-only operations cause zero persistent domain-state changes.
- **SC-007**: Offline bootstrap and local start succeed without gh; provider outages are actionable and do not suppress successful providers.

## Assumptions

- Single local user; live repository-scoped backlogs only. Persist settings and selection preferences, not item lists.
- Scope excludes personal/global or merged views, assignment/edit/status mutations, local-Work indicators, advanced browsing query editors and MCP server implementation.
- Provider configuration values contain query/project data; credential management is external. Existing repository identity rules apply unchanged.
- GitHub public-host repository support is the initial baseline. Native paging and ordering are provider responsibilities. Item start URLs use HTTP(S); pure saved settings inspection requires a locally resolvable clone.
- The adjacent marketplace branch is the source for reusable GitHub integration; release packaging must use the builtin pipeline and preserve explicit upgrades.
