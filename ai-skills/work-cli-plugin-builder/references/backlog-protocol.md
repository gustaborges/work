# Backlog Provider protocol

A `backlog-provider` component requires `name`, `role` and `entrypoint`, and may declare `runtime`, `display_name` and `description`. It forbids every activation field. See the [generated types](generated/role-matrix.md).

One process per call: one JSON object on stdin, one on stdout (1 MiB), 30 seconds. `operation` is `discover` or `list`. The request carries `repository` (`path`, `name`, `git_fetch_urls` without credentials) and `repository_config`.

## discover

Return `status`: `applicable`, `inapplicable` (no views; a normal answer for another host), `authentication-required`, `configuration-invalid`, `dependency-unavailable` or `execution-failed`. Do not fetch items here.

`views` entries have `id` (portable name, unique, never starting with `custom-`), a nonempty `title`, `config` defaults and `remote_search`. To accept user settings declare `repository_schema` and `view_schema`; set `custom_views` (and `custom_remote_search`) to let users add views.

Schemas are a subset of JSON Schema: a root object with `properties`, `required` and `additionalProperties: false`; `string`, `boolean`, `integer`, `number`, `array` with `items`, `enum` and `default`. Any other keyword is rejected. No schema means only `{}` is accepted. Never ask for credentials.

## list

The request adds `view`, `view_config`, `limit` (1-100), `cursor` (null for the first page) and `search` (only for views with `remote_search`). Return `status: "ok"`, `items` and, while more remain, a nonempty `next_cursor` that differs from the one received.

Items have `id` (unique within the view), `title`, `url` (absolute HTTP(S), no user information) and optional `metadata`. One invalid item rejects the page. Keep your native ordering. Scope `search` to the repository: user text must not widen the query.

Any status other than `ok` reports a failure; never answer a failure with an empty list.

## Settings and identity

Work stores per-repository settings and view choices bound to the installed source registration. A top-level property in a user override replaces the preset's value. Views are addressed as `plugin@marketplace/component/view`.
