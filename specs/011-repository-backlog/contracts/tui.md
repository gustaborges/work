# TUI Contract

ADR-0021, ADR-0037, ADR-0038 and spec-003 theme/presentation contracts are normative. Use generic async picker in internal/present with baseFrame, theme.Theme, layout/geometry/session, and CLI adapter. Existing picker models remain intact; present may import no backlog domain.

## Item screen

```text
Backlog · payments-api

Open issues · GitHub Issues
Search: payment
❯ #142   Fix payment retry handling
  #138   Add refund validation

Loaded 50 · more available
─────────────────────────────────────
↑↓ Navigate   Enter Start   / Search
Tab Change view   r Refresh   Esc Back
```

Active view and provider always visible; active view uses existing active-tab/Primary emphasis, provider label muted. Primary title and focus marker. Focused identifier/title bold terminal foreground, unfocused names normal terminal foreground; metadata muted even focused. Full-row quiet Focus tint when supported, no reverse video, no palette or new decorative marks. Warning for recoverable failure, Danger fatal, loading/count/search scope muted. No top ruler. Footer separator muted; key foreground, hint description muted. Keys and descriptions wrap together. Optional metadata compact and clipped/wrapped by existing helpers, no orphan metadata. Single-line entries compact, one blank between multiline entries where height permits. Use measured header/search/status/footer and complete entry heights, <16 rows remove decorative gaps, <12 remove separator; prioritize active control over history. Text markers and labels carry meaning with no color. Do not force ANSI in non-TTY. Use safe display projection for provider text and credentials.

## View screen

```text
Backlog · payments-api

GitHub Issues
❯ Open issues
  Assigned to me
  Unassigned issues

Other provider
  Ready for development
─────────────────────────────────────
↑↓ Navigate   Enter Open   Esc Back
```

Muted group headings with provider display identity; disambiguate duplicate names with qualified ref. Focus style identical to item rows. Opening with one/remembered/preferred view skips this screen; Tab always opens it from active items. Esc returns prior query/focus without updating preferences; on initial picker Esc cancels. Selecting a view remembers it and starts first page. Switching views never starts a Work.

## Controls and asynchronous behavior

- Up/down (and j/k outside editing); Enter starts actionable focused item, or opens focused view.
- / enters editable search; Esc leaves editing, preserves query; a clear search binding advertised in edit mode. Tab available while editing. Remote search debounced 250 ms, each changed term invalidates generation immediately. Local filter remains on loaded pages.
- r refreshes selected view, or retries failed page if a continuation failed; explicit PageDown/End loads one more even at zero local matches; show this binding whenever continuation exists. Near last three visible rows trigger one request, no infinite empty-page fetch.
- Ctrl+C cancels, Esc backs/cancels outside edit. No additional confirmation in picker; restore terminal then runStart URL. No selected item may bypass ordinary start confirmation.
- Loading retains rows/focus/navigation; failed continuation shows Warning and retry; failed first page offers refresh/switch/back. Empty shows valid zero count and same available controls. Footer reflects actual bindings (omit Enter if no item). Stale response cannot alter rows, focus or screen.
- Tests verify dark/light truecolor, ANSI256/ANSI16, NO_COLOR, focus tint and foreground weight, 80x24, 40x12, <12 rows and narrow/wide resize; Unicode widths, safe text, full bindings and complete entry boundaries. PTY tests verify alt buffer restored before start, cancellation, compact receipts and stdout hygiene.
