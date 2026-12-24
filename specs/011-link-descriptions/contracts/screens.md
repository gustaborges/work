# Contract: Resume and archive rows

```text
  Resume a Work

❯ repo_work  automatic-link-discovery-2                     #433 open
  12 minutes ago • feature/automatic-link-discovery-2

  repo_realizzo-plus  import-same-day-restriction           !87  draft
  15 minutes ago • bugfix/import-same-day-restriction
```

```text
  Archive Works

❯ [ ] repo_realizzo-plus  calculator                        #12  open
      3 days ago • feature/calculator                       ! Uncommitted changes

  [ ] repo_work  automatic-link-discovery-2                 #433 open
      12 minutes ago • feature/automatic-link-discovery-2
```

## Layout

- Line 1: marker, (archive: checkbox,) `WorkRow.DisplayName`; right column: label and status.
- Line 2, indented to the name: `<relative time> • <branch>`; right column: archive's warning.
- One blank line between Works; none after the last. A Work is never split across the viewport.
- Right column: 22 cells starting at `min(width, 88) - 22`. Left text is truncated with `…`
  before it; on line 2 the branch is what gets cut. A truncated name keeps its trailing
  `(<id>)`, the part that tells Works with the same repository and branch apart.
- Label is padded to 4 cells, then a space, then the status; overflow is truncated.
- Width < 65: line 2 is `<label> <status> • <time> • <branch>`; archive's warning takes its own
  third line, as today.
- `list_links` empty or no data anywhere: same layout, column blank.

## Cell content

First key of `list_links` for which the Work has a link; its label and status. No link, or a
link without a description: blank. Never checked and a check is running: `…`. While rechecking,
the saved value stays.

## Behaviour

- Tone colors only the status word; without color the words carry the meaning.
- The focused row's tint covers both lines.
- Filter matches name, branch, time, label and status, and follows live updates without moving
  the cursor to another Work.
- Archive keeps dirty Works first; its old preview line ("Opened …") is removed, since line 2
  shows the time. The review and follow-up screens are unchanged. Link checks keep running
  behind them, so backing out returns to a live list; they end when the list closes, before
  anything is archived.
- Receipts are unchanged.
- `o` on either list opens the address of the row's link (the first listed key with a value,
  described or not). Ignored on details and review screens; typed while filtering. The
  `o open link` hint shows when any row has a link.
- A notice above the hints clears on the next key: `no link to open`, `not a web address: <value>`,
  or `could not open a browser; the link is` followed by the whole address.
