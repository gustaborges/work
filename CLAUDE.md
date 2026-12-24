<!-- SPECKIT START -->
For technologies, project structure, commands and active feature guidance, read
`specs/011-link-descriptions/plan.md`.

Active feature: **011 — Link Descriptions and Refresh**, spanning this repository and
`work-cli-marketplace` (worktrees side by side, same branch name). Spec, plan,
contracts and tasks are under specs/011-link-descriptions/. Stack remains Go 1.26
with no dependency upgrades; Work state moves to schema 4 (additive).

<!-- SPECKIT END -->


## Comments

Write comments only when they add context the code cannot clearly express—especially *why*,
constraints, trade-offs, invariants, and workarounds. Do not narrate obvious code; improve
names or structure instead.

Document every public API in SDKs and libraries: purpose, inputs, outputs, errors, side
effects, lifecycle/thread-safety requirements, and noteworthy constraints. Keep comments
concise and update them with code changes.

Motto: **Code shows what; comments preserve why.**
@AGENTS.md
