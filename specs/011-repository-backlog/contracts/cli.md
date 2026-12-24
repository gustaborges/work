# CLI and Service Contract

Daily: `work backlog [repository]` interactive only. Missing argument uses Git root or collects source; same Starter/locator journey, including ambiguous clone choices. No workspace setup until selected URL is handed to runStart. Ordinary terminal exit/cancel and receipts per ADR-0021. No new static home menu.

Direct surface under repository backlog (avoids repository named list collision):

```text
work repository backlog provider list [--repository SOURCE] [--json]
work repository backlog view list [--repository SOURCE] [--json]
work repository backlog item list VIEW [--repository SOURCE] [--limit N] [--cursor TOKEN] [--search TEXT] [--json]
work repository backlog config show [--repository SOURCE] [--json]
work repository backlog provider set PROVIDER --config FILE [--repository SOURCE]
work repository backlog view add PROVIDER ID --title TITLE --config FILE [--repository SOURCE]
work repository backlog view override VIEW [--title TITLE] [--config FILE] [--repository SOURCE]
work repository backlog view hide VIEW [--repository SOURCE]
work repository backlog view show VIEW [--repository SOURCE]
work repository backlog view remove VIEW [--repository SOURCE]
work repository backlog view order VIEW... [--repository SOURCE]
work repository backlog view prefer VIEW [--repository SOURCE]
work repository backlog reset [--repository SOURCE] [--yes]
```

PROVIDER is fully qualified component ref; VIEW = plugin@marketplace/component/view-id. Resolve against current source registration only, reject ambiguous/unavailable mutation targets except reset; config show includes dormant structured owner refs. Custom add ID prefixed custom-; duplicate rejected. Override fields replace prior fields supplied, omissions preserve. Hide/show preset only; custom removal via `view remove VIEW` or reset. Order accepts a unique partial ordered set, validates visible refs and appends unspecified in default order. Reorder group order follows first ref. Provider settings and view config files are JSON objects, no credentials. No flag expansion or shell command execution. Preview via item list on an existing view; schema validation and current owner checks precede publication. Service-specific validation reported during discovery/list remains provider-owned; live preview is separate from mutation. Reset confirm/--yes, ordinary acknowledgment for other explicit mutations. If no source/current repository, direct commands return actionable usage; no TUI even for ambiguous matches.

Read JSON: provider list returns structured owner, applicability/status, schemas/defaults, capabilities and sanitized diagnostic; view list returns effective views, status, refs, preferred/last-used eligibility and provider diagnostics; item list returns ordered bounded items and opaque continuation, provider/view reference; config show returns stored record with dormant refs and status only when known locally. Machine output stdout single JSON result, errors stderr, no ANSI. Successful partial discovery exits 0 with statuses; all unavailable for live view discovery uses typed actionable diagnostic (provider list still returns inspection statuses). Item empty exits 0. Use existing exit/diagnostic conventions (allocate codes from next available after 66 as needed); no new auto-bootstrap. Config show uses pure locally resolvable repo identity, no Starter/provider execution, no locks, no network, no state creation; explicit names/URLs needing locator/Starter resolution require an already resolved path or current repo for pure inspection. Live provider/list commands use shared resolver and guarded invocation, permit coordination locks, do not publish/repair/reseed domain state. No plugin invocation if none installed.

Service methods independent of Cobra/present: ResolveRepository, Discover, EffectiveViews, ListPage, InspectConfig, ValidateConfig, ApplyConfigMutation, RememberView. Start uses existing runStart, not a replacement creation API. Typed outcomes and context cancellation throughout.
