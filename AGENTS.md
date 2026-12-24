<!-- SPECKIT START -->
For additional context about technologies to be used, project structure,
shell commands, and other important information, read the current plan
at specs/013-pull-request-review/plan.md
<!-- SPECKIT END -->

## Commit conventions

Use Conventional Commits with an imperative title under 70 characters. If a commit changes files under `specs/<id>-<slug>/`, append ` per spec-<id>` to the title. Add a body explaining why when useful.

Before committing, inspect the status, diff, and recent commits, and stage only relevant files. Do not bypass hooks or amend unless requested. Do not push unless requested.

If commit signing is enabled, verify the signing agent and key are available first. If they are unavailable, stop and ask for the key or agent to be unlocked; never bypass signing.

When marketplace, plugin, semantic-convention or IPC contracts change, review and update ai-skills/work-cli-plugin-builder references and templates in the same PR. Run go generate ./ai-skills/... and review the generated differences, then explicitly run make skill-lock. Verification must never regenerate or re-pin in CI. Descriptors do not prove prose correctness; review unrepresented behavior and fixtures.
