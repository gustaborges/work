# Component roles and protocols

Read the [generated role/IPC contract](generated/role-matrix.md) and [manifest role constraints](generated/manifest-schema.md). Commands execute directly with JSON stdin, bounded stdout (1 MiB) and a stderr tail (4 KiB). Runtime must be present for selected installation. Installation/discovery never execute components.

- Starter: receives arg, returns repository reference (path, git_fetch_urls, name or query), optional base_branch/start_modes/meta/links/modes. Patterned starters match arguments; a starter without pattern is fallback. Return real repository information.
- Repository Locator: declares accepts from name/git_fetch_urls/query, receives repository and repository_roots, returns matches containing repo_path. Return actual Git roots, not fabricated paths.
- Importer: runs because of on, manual, provides or a Reviewer of the same plugin naming it; optional inputs. Receives inputs and output_dir. Write only under that provided directory. Empty stdout or one JSON object is accepted; returned object fields are ignored.
- Reviewer: an interactive tool that reviews a pull request. It lists what it requires and what is optional, and takes over the terminal; see [Reviewer and providers](#reviewer-and-providers).
- Backlog Provider: lists a repository's trackable items. Follow the [backlog protocol](backlog-protocol.md). Pair it with a Starter whose pattern accepts the item URLs.
- Linker: declares owned key plus at least one of discover, describe or manual. Receives a batch of items and answers them one by one; see [Linker protocol](#linker-protocol). Automatic discovery requires its event declarations to run.

Events currently include start:finalized and refresh:requested. Only a Linker's discover.on may subscribe to refresh:requested: refresh never runs Importers. Starter restrictions use bare contribution names or plugin@marketplace/component. Inputs use work:key, meta:key or link:key with optional :optional. Work facts are limited to the generated list; base_commit, the commit the Work started from, is absent on older Works, so declare it `work:base_commit:optional`. Public semantic keys are dotted lowercase segments. Relative private publication/declaration keys use plugin.<encoded-plugin>.<local>; cross-provider input keys use plugin.<encoded-plugin>@<encoded-marketplace>.<local>. Encode dots in owner names as %2E. The ~registration suffix is core storage only. A plugin may publish only its own private keys. Never expose core-only state through undeclared inputs.

## Starter mode context

Input remains exactly `{"arg":"<source>"}`; choosing a mode does not invoke the Starter again. Optional `modes` maps `new`, `contribution`, and `fork` to links/meta overrides. It does not offer modes: `start_modes` still offers only contribution/fork, and contribution requires a nonempty `base_branch`. With no offers, creation uses new.

```json
{
  "repository": {"name": "project"},
  "base_branch": "feature/source",
  "start_modes": ["contribution", "fork"],
  "meta": {"plugin.example.title": "shared"},
  "modes": {
    "contribution": {"meta": {"plugin.example.title": "contribution"}},
    "fork": {"meta": {"plugin.example.title": "fork"}}
  }
}
```

Absent/null/empty modes mean no overrides. Every present entry must be an object with a known name; omitted/null links/meta maps are empty. Links require nonempty string values; metadata accepts any JSON value, including null. All base and mode publication keys must satisfy the same semantic-key and plugin ownership rules, including unselected entries. Invalid mode shapes, names, maps, keys or values fail with starter-response-invalid (37) before materialization. Unknown entry fields cannot change repository, branch, mode offers or core state.

The core shallowly overlays the selected maps on shared links/meta, with selected values winning; null metadata replaces a value, without deleting its key. It then binds effective private keys to the Starter provider/current source instance. Unselected context and the modes map do not persist.

## Reviewer and providers

`work review <link>` asks the Starter for `modes.review`, checks the pull request's code out in a disposable area, produces what the Reviewer asks for and starts it there.

A Starter offers review with `start_modes` containing `review` and a complete `modes.review`: `links` with `scm.pull_request`, `repository` (where to find the clone, with `git_fetch_urls`), `name` (the area's name, such as `pr-123`), `head_ref` (a ref in the target repository that also covers forks), `target_branch`, and optionally `head_branch`. `scm.pull_request.title` and `scm.pull_request.author` metadata label the review lists.

```json
{
  "repository": {"name": "project"},
  "start_modes": ["review"],
  "modes": {"review": {
    "links": {"scm.pull_request": "https://forge.example/o/project/pull/7"},
    "meta": {"scm.pull_request.title": "Add link descriptions", "scm.pull_request.author": "octocat"},
    "repository": {"git_fetch_urls": ["https://forge.example/o/project.git"], "name": "project"},
    "name": "pr-7",
    "head_ref": "refs/pull/7/head",
    "head_branch": "feature/links",
    "target_branch": "main"
  }}
}
```

Each `requires` and `optional` item is either a string naming an Importer of the same plugin or `{"capability": "<public key>", "into": "<folder>"}`. A capability is produced by any installed Importer that declares it in `provides`; `pattern` (RE2) limits it to the links of one forge and needs exactly one required `link:` input. Files go to the item's `into`, else the Importer's `into`, else the paths the Importer wrote. An Importer that cannot produce its content exits non-zero so the next one is tried; "nothing there" is success with an empty document. A missing required item keeps the Reviewer closed; a missing optional one warns.

Only what the Reviewer declares runs: start subscriptions do not apply. A Linker with `discover.automatic` is asked, once, for a link a provider needs and the area lacks.

The Reviewer starts as `<runtime> <entrypoint> ARGS...` in the area's folder with the terminal as its standard streams. No JSON is sent or read and Work adds no environment variables; ARGS are what followed `--`. `work status --json` there gives the link, the worktree (`location`), the target (`base_branch`), the merge base (`base_commit`) and the head (`head_commit`). Ctrl+C is the Reviewer's to handle. Everything in the area is deleted by the next review, so publish what must last.

## Linker protocol

Stdin holds 1 to 20 items. An item without `value` asks to discover the link; one with `value` asks to describe it. `inputs` holds only that item's declared inputs.

```json
{"items": [
  {"id": "1", "inputs": {"branch": "feature/a"}},
  {"id": "2", "value": "https://example.test/pr/2", "may_replace": true, "inputs": {"branch": "feature/b"}}
]}
```

```json
{"items": [
  {"id": "1", "value": "https://example.test/pr/1", "label": "#1", "status": {"text": "open", "tone": "success"}},
  {"id": "2", "error": "HTTP 401"}
]}
```

Leave an item out when there is nothing to report; empty stdout or `{}` means that for all. Any other object without `items` is rejected as an invalid response. Discovery needs `value` to report a find; `label` and `status` are optional. A description omits `value` or repeats the one sent. It may answer with a different, more recent link only when `may_replace` is true, which is never the case for a value the user set with `work link`. `label` and `status.text` hold 1 to 32 characters without control characters; `tone` is neutral, info, success, warning or danger; `status.final: true` stops lists from rechecking the link. An `error` item holds only `id` and `error`, and keeps the saved data.

An unknown or repeated id, output that is not one object, or a nonzero exit fails the whole run. A bad item fails alone. Handle every item independently and answer them in one forge request where possible.

`describe` is an object with an optional `pattern` (RE2) limiting which saved values the Linker is given, and optional `inputs`. Work refreshes links on `work refresh`, which checks every eligible link, and while its resume or archive list is open, which checks only stale, non-final ones. Nobody is waiting at a prompt, so never ask for input.

For a pull or merge request use the public keys `scm.pull_request`, `scm.forked_pull_request` and `scm.pull_request.number` (an integer), and the status words open (success), draft (neutral), merged (info, final) and closed (danger), so lists read alike across forges. Discover a request only on evidence that it belongs to the Work, such as a commit made on its branch; a matching branch name is not enough.

## Automatic Linker phase

At start:finalized, an automatic Linker is silently skipped when its output key already exists in the initial Work links. Private keys are compared using the actual provider/current source-instance storage identity. This happens before subscription diagnostics and input resolution, without invoking the component or producing a run receipt. Manual work link can still replace a known value.

All Linker eligibility and projected inputs are fixed before that phase starts. One Linker's output cannot enable another during the phase or suppress another initially eligible Linker for the same missing key. Importers evaluate afterward and may consume Starter-published or discovered context. Existing activation, subscription, filter and required-input checks still apply to missing-key Linkers.

The Python scaffold demonstrates all six roles without running anything during management validation. Adapt behavior and test actual invocation separately; parser acceptance alone cannot prove runtime behavior.

On Unix, Work receives terminal Ctrl+C for Importer and Linker invocations that it can cancel, then stops the component and helpers in its process group. Use the supplied pipes for IPC and keep temporary Importer output under `output_dir`. Cancellation can stop a component before it runs its own cleanup.
