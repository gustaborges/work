# Data Model

## Repository context
Resolved canonical clone path, name and deterministic fetch URLs (origin first, then named remotes sorted, each configured fetch URL in Git order). Remove HTTP credentials/query secrets from provider context and display; identity uses SHA-256 of exact existing repoidentity.Identify result, preserving equality across clones. No persisted local clone context.

## Owner and view references
Owner = canonical plugin@marketplace/component plus provenance registration ID. Guard additionally captures current revision; revision is ephemeral and does not invalidate remembered config for ordinary updates. View reference = owner + stable view ID; preset and custom namespace distinct (custom IDs use reserved custom- prefix, providers forbidden that prefix). Names are labels only. Re-registration retains dormant old owner records; no automatic adoption.

## Persistent repository record
Schema 1 document maps repo digest to records containing provider settings by owner, preset overrides by view ref (optional title/config override), hidden preset refs, custom definitions (ref, title, config), ordered refs, optional preferred ref and optional last-used ref. Missing document means empty; invalid persisted shape fails closed. JSON values restricted by declared schema when applied; dormant records retained even when current schema changes. Reset deletes selected repository record, including dormant settings and preferences. Publish via finite adminstate journal, include image in recovery allowlist and snapshots. Compare affected prior record on configuration write, reject stale update, merge unrelated records; preference write patches only last-used and checks eligibility/current owner. No remote calls inside write transaction.

## Effective view
Resolve provider defaults, overlay repo settings and preset override fields, add custom views, exclude hidden entries from browsing; expose unavailable/dormant reasons through inspection. Validate effective values against current schema. Order stored eligible references first, append new defaults in discovery order; group by deterministic provider ref then within-provider order in TUI (group order follows first eligible ref). Preferred and last-used are fallback candidates only when currently available.

## Page and browse state
Query identity = repo digest and clone context + owner + revision + view + canonical effective config + remote search. One outstanding request per active chain; monotonically increasing generation, cursor history, first-seen identity set, loaded rows, focus ID, local search/filter, next cursor, pending/failure/exhaustion state. New generation discards prior rows on refresh/view/remote query change; stale messages ignored. Failed continuation keeps cursor and rows. Empty progressing page permits explicit next. Programmatic continuation wraps provider cursor with query digest, validates before execution (opaque to CLI clients, no authentication claims); no server-side cursor store.

## State transitions

- Discovery: enabled snapshot → applicable / inapplicable / failed; partial successes survive.
- Open: choose last-used → preferred → sole view → picker, record actual selection only.
- Browse: initial load → ready/empty/error → continuation loading → appended/failed/exhausted. Switching to picker preserves previous query/focus on Esc; choosing another starts new generation.
- Start: recheck component revision, restore terminal, call standard URL journey. No Work state before normal confirmation.
- Configuration: read snapshot → validate proposed record/schema/optional preview → revalidate owner and affected record under write guard → publish or reject; no partial mutation.
