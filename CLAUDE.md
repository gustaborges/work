<!-- SPECKIT START -->
For technologies, project structure, commands and active feature guidance, read
`specs/013-pull-request-review/plan.md`.

Active feature: **013 — Pull Request Review**. Spec, plan, contracts and tasks are
under specs/013-pull-request-review/. Stack remains Go 1.26 with no dependency
upgrades; Work state moves to schema 6.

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
