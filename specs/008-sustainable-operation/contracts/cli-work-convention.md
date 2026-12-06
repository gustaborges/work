# Contract: Convention Administration

```text
work convention
work convention show [--json]
work convention set <CONVENTION>
```

Retain existing repository identity resolution from any clone: origin URL, sorted root commits, then path for the established shallow/no-remote case. Outside a usable Git repository return existing actionable error. Inspection may invoke existing read-only Git identity commands but never bootstrap, change Git, create Work-home state, update recent access or save memory.

Show reads the remembered string and effective availability independently. Existing JSON keys identity and convention remain; add available and unavailable_reason:

```json
{"identity":"repository-identity","convention":"team","available":false,"unavailable_reason":"provider-unavailable"}
```

No choice gives convention=null, available=false, reason=not-set. An available choice gives available=true/reason=null. Human output retains `work: convention <NAME>` for available choices and `work: convention not set` for absence; an unavailable stored choice adds an explicit unavailable label and install/enable/set guidance. Shared convention names remain available while any owning package is enabled under existing prefix/catalog semantics.

Set accepts an exact available convention name under existing catalog semantics, rejects --json, and retains `work: convention set to <NAME>`. Under the administration lock reload current catalog and memory, validate availability, upsert only the current repository identity and commit. Never overwrite another repository's concurrent choice or modify existing Work snapshots/branches.

Only the bare `work convention` hub requires a valid enclosing Work, discovered through its canonical snapshot, including from nested directories and directory symlinks. After existing argument, flag, and noninteractive usage checks, this read-only membership check runs before administration reads, Git validation, or terminal initialization. Absence returns `target-not-found`/21 with “No Work found for the current directory.”; an invalid enclosing snapshot retains `snapshot-unreadable`/25. Membership does not require active status. Existing Git repository validation still applies after membership succeeds. Direct `show` and `set` remain available from ordinary Git clones without Work membership.

The hub initially inspects without writing and opens a convention picker directly. It shows repository scope and aligned Convention, Plugin, and State columns. The owning plugin is shown for every option, including duplicate names; provider-declared patterns and example branches are absent from list rows. The available current choice has a persistent Current label. A remembered unavailable choice is shown as a warning with its full reference and a reason, while disabled providers contribute no selectable rows. With no available choices, show install/enable guidance and an exit shortcut.

Enter opens details for any available convention. Details show the qualified convention reference, owning plugin, marketplace, credential-safe installed source (Included with Work for builtins), and literal provider-declared branch patterns in declaration order. Long values wrap in terminal cells and the detail body scrolls independently of the actions. Back is initially focused. Replacements offer Use convention; the current choice instead displays Current convention and cannot be saved again. Back/Esc returns to the same picker focus and scroll; Esc at the picker exits normally without a receipt. Ctrl+C retains cancelled/20.

Only accepting Use convention runs the reviewed mutation. During the write, navigation/cancellation keys are disabled. Success closes the alternate screen and emits exactly one acknowledgement: the existing themed success mark followed by Changes saved successfully. No patterns, equivalent command, or intermediate receipts are printed. Failures restore the terminal and report the existing diagnostic without a success receipt. Bare noninteractive invocation returns usage/2 as before. Direct show/set output and JSON remain unchanged.

During non-contribution `work start`, a remembered unavailable name stays persisted until an explicit replacement is accepted. Interactive creation asks for an available replacement even if only one exists; noninteractive creation fails convention-unknown/38 with enable/install/set guidance. A new repository with no remembered choice retains the existing sole-available-convention default behavior. Contribution mode still bypasses convention selection. Final memoization reloads memory under lock and rejects changed reviewed choice/provider state instead of silently overriding it.

Inspection is pure; cancellation or leaving without confirming saves nothing. Normal views/diagnostics must redact credentials embedded in a repository identity's origin URL while retaining the raw identity privately for matching. No replacement is inferred from removal, update or disablement.

Codes remain usage/2, bootstrap-failed/16 for malformed stored non-journal state, cancelled/20, target-not-found/21 and snapshot-unreadable/25 for hub membership, convention-unknown/38; concurrency/recovery use additive 53–56. US5/FR-025–FR-031; Q1/Q11–Q12 verify unavailable choice across clones, shared owners, explicit replacement and unchanged historical Works.
