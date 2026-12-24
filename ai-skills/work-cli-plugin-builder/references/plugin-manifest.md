# Plugin manifests

Read [generated manifest rules](generated/manifest-schema.md) and the [complete scaffold](../templates/marketplace/plugins/example/plugin.json). Name must match the listing; version is an opaque nonempty string. Components and conventions belong to one atomic plugin package. Runtime is optional for directly executable entrypoints; portable text scaffolds declare python3 and require it installed on the consumer's PATH. Entry points are invoked directly, without a shell; do not include a shell command line in entrypoint.

Manifest JSON decoding differs from catalog strictness: duplicate object keys overwrite, and null component/convention collections decode empty. Unknown keys and fields forbidden for a role fail. There is no invocation, capabilities, hooks, priority or score field. Do not invent schema fields.

A Reviewer is shown by `display_name`; its items and the `provides`, `pattern` and `into` of Importers are described in [component roles](component-roles.md#reviewer-and-providers):

```json
{"name": "review", "role": "reviewer", "display_name": "Example reviewer", "entrypoint": "bin/review.py", "runtime": "python3",
 "requires": [{"capability": "scm.pull_request.description", "into": "context/description"}],
 "optional": [{"capability": "scm.pull_request.comments"}]}
```

`into` is a clean relative folder: no `..`, not under `worktree` and not the snapshot. The same item appears once across both lists.

A Linker's discovery and description are declared separately; see [component roles](component-roles.md#linker-protocol):

```json
{"name": "pr", "role": "linker", "key": "scm.pull_request", "entrypoint": "bin/pr.py", "runtime": "python3",
 "discover": {"automatic": true, "on": [{"event": "refresh:requested"}],
              "inputs": ["work:worktree_path", "work:branch", "work:base_commit:optional"]},
 "describe": {"pattern": "^https://example\\.test/pr/[0-9]+$"},
 "manual": {"display_name": "Pull request"}}
```

Conventions provide named prefix templates using {slug}. Starter selection uses pattern or fallback; competing fallback providers require separate selected-install validation homes. Bump version on behavior changes. Validate complete discovery and selected installation separately.
