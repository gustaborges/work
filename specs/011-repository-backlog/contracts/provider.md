# Backlog Provider Contract

Role backlog-provider requires name, role, entrypoint; optional runtime, display_name, description. Forbid pattern, accepts, on, manual, inputs, key, discover and convention fields. Register normally; registry effective role only. No semantic-convention additions.

One executable receives one JSON object; operation discover or list. Standard subprocess rules, no shell, 1 MiB stdout, bounded stderr, existing cancellation and kill grace, 30 s deadline. Guard selected current revision via adminstate.WithInvocation. No invocation while a write transaction or UI input is held. Version through existing manifest/plugin protocol evolution; old roles unchanged.

## Discover

Request example
```json
{"operation":"discover","repository":{"path":"/repo","name":"repo","git_fetch_urls":["https://github.com/acme/repo.git"]},"repository_config":{}}
```
Successful response
```json
{"status":"applicable","views":[{"id":"open","title":"Open issues","config":{},"remote_search":true}],"repository_schema":{"type":"object","properties":{},"additionalProperties":false},"view_schema":{"type":"object","properties":{},"additionalProperties":false},"custom_views":true}
```
Statuses applicable, inapplicable, authentication-required, configuration-invalid, dependency-unavailable, execution-failed. Inapplicable is normal, no views; error statuses carry no executable views. Configuration-invalid may return schemas/defaults to permit repair. Work-authored diagnostics with bounded debug stderr; no arbitrary provider error interpolation. Stable portable IDs using pluginid name grammar, unique per owner, custom- prefix reserved, nonempty titles. Discovery does not retrieve item pages; provider defaults may differ by preset. View schema applies to all effective views, repository schema to repository settings. Missing schema means empty object only, custom_views false unless declared. Remote-search capability for custom views explicitly declared by provider in discovery (custom_remote_search boolean).

Schema subset: object with properties, required, additionalProperties false; string, boolean, integer, number, arrays with items, enum, default; reject unsupported keywords, refs, nested open objects, mismatched defaults and duplicate JSON keys. Validate bounded depth (16) and config payload (64 KiB); apply defaults recursively then overlay specified values; override at top-level property replaces entire value. No credentials or secret fields; generic validation cannot detect arbitrary secret content. Provider keeps service-specific validation and auth.

## List

```json
{"operation":"list","repository":{"path":"/repo","name":"repo","git_fetch_urls":["https://github.com/acme/repo.git"]},"repository_config":{},"view":"open","view_config":{},"limit":50,"cursor":null,"search":"payment"}
```
```json
{"status":"ok","items":[{"id":"142","title":"Fix payment retry handling","url":"https://github.com/acme/repo/issues/142","metadata":"optional"}],"next_cursor":"opaque"}
```
List failure statuses same as discovery except inapplicable is invalidated view. Limit integer 1–100 default 50. IDs nonempty opaque strings, unique by provider within a view; title nonempty, URL absolute HTTP(S) without userinfo or controls (ordinary Starter source), metadata optional string. Validate entire page before merging. Missing/null cursor means exhausted; empty cursor invalid; reject cycles (including repeated token), excessive items, malformed/empty JSON and size overflow. Deduplicate by identity across pages preserving first occurrence. Provider owns order/search and cursor implementation. Empty page with next cursor is permitted; require explicit load-more after empty/no-new page to avoid spin. Remote search sent only when supported; local search is case-insensitive substring across identifier/title/metadata, preserves order. Programmatic reads may pass search for supported remote search only; unsupported search returns explicit capability/usage guidance. Partial discovery surfaces per-provider statuses; no successful visible views gives actionable classification; selected empty list succeeds.

Revision change produces retry/rediscovery, never reuses stale cursor; selection rechecks guarded revision. Cancel on generation change or exit; late responses ignored. GitHub search enforces repository and issue-only constraints, rejects query escaping scope; report truncation honestly. Native gh calls bounded by parent context, no token in stdout/stderr. Sibling implementation must pass same fixtures.
