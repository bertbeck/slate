# Slate: core vs plugin audit (Phase 1)

Audited commit `b1a7d2e` (main) on 2026-12-02. The work goes on branch `feature/plugin-sdk`.

## Stack and layout (confirmed)

| Part | What it is |
| --- | --- |
| `backend/` | Go 1.24, module `slate`, Gin + GORM + Postgres. Entry point `cmd/server`, dev seeding `cmd/seed-demo`. |
| `backend/internal/app` | Wiring. `app.go` wires the core services; `extend.go` mounts "features added after the core" (dashboard, exports, imports, digest, intake); `background.go` runs the digest ticker. |
| `backend/internal/features/*` | One package per feature (auth, users, workspaces, projects, items, sprints, notifications, tokens, dashboard, digest, exports, imports, intake). |
| `backend/internal/{common,config,database,mail,middleware}` | Shared types (`Actor`, roles, errors, pagination), env config, GORM `AutoMigrate`, mailers, HTTP middleware. |
| `frontend/` | Flutter (web, macOS, iOS, Android), `go_router`, `flutter_bloc`, `dio`. `lib/app` (router, theme), `lib/core` (API client, models, shared widgets), `lib/features/*`. |
| API | Everything under `/api/v1`. Workspace data under `/api/v1/workspaces/:ws/...`, behind `required` auth + `WorkspaceScope` middleware, which produces a `common.Actor` with a role (owner, admin, member or guest). |

The repo still uses `backend/` and `frontend/`, not `apps/` and `services/`.

## Summary table

| Area | Classification | Key files | Depends on | Notes |
| --- | --- | --- | --- | --- |
| Auth: magic link, Google sign-in, JWT sessions | **CORE** | `features/auth/*`, `middleware/middleware.go` | users, workspaces (invite accept), mail, config | Data: users, identities, magic_link_tokens. Security boundary. |
| Users and account (me, data export, delete account) | **CORE** | `features/users/*`, `auth/handler.go` (Me, Export, DeleteMe) | auth, workspaces, items (erasers/exporters) | Already has a small registry (`RegisterEraser`, `RegisterExporter`), the only existing extension seam. |
| Workspaces, members, roles, invitations | **CORE** | `features/workspaces/*` | users, notifications, mail, config | Data: workspaces, memberships, invitations. **Also stores digest settings** (`slack_webhook_url`, `digest_hour`, `timezone`). |
| Permissions | **CORE** | `common/types.go` (`Actor.IsAdmin/CanWrite/IsGuest`), `projects.Authorize`, `middleware` | none | Role checks are spread through the services (`if !a.IsAdmin()`, 15+ places). There is no central permission or scope registry. |
| Projects, project members, labels, weekly goal, intake token | **CORE** | `features/projects/*` | users | Data: projects, project_members, labels. Everything else depends on `projects.Authorize`. |
| Items: task, bug, feature, issue, deficiency, goal; sub-items; move, triage, verify, vote, watch, keep, bulk, quick add | **CORE** | `features/items/*` (15 files; `patch.go` 700 lines, `service.go` 683) | projects, users, workspaces, notifications, config | Data: items, item_labels, votes, watchers. Sub-items use `Item.ParentID`. Goal rules live in `patch.go`/`service.go`. |
| Comments and @mentions | **CORE** (inside items) | `items/comments.go` | notifications, workspaces (member lookup) | Data: comments. Mentions are resolved with a regex against workspace members. |
| Attachments and file download | **CORE** | `items/attachments.go`, `GET /api/v1/files/:id` | items, disk (`ATTACHMENTS_DIR`) | Data: attachments table plus files on local disk. Security-sensitive (file serving). |
| Activity log | **CORE** | `items/activity.go` | items | Data: activity. Every change is recorded here, so it is the natural source for plugin events. |
| Notifications (in-app) | **CORE** | `features/notifications/*` | none | Data: notifications. `Notify()` is called inline from items **inside the DB transaction**. |
| Search | **CORE** | `items/filter.go` (`Search`), `database.go` (tsvector + GIN index) | items, projects | Postgres full-text search on items. |
| Sprints, commitments, velocity | **CORE** (data); velocity is **NEEDS REFACTOR** | `features/sprints/*` (`calc.go` velocity/burndown) | items, projects | Data: sprints, commitments. A DB index enforces one active sprint per scope. |
| Goals view | **CORE** data / UI could become a plugin later | `frontend/.../projects/goals_view.dart`; goal rules in items | items | Goals are an item kind, not a separate feature. |
| Inbox triage | **CORE** | `items/handler.go` (`/triage`), `frontend/.../inbox/inbox_view.dart` | items, projects | Triage is an item status change. |
| Public intake form | **NEEDS REFACTOR** (plugin candidate later) | `features/intake/intake.go` (87 lines), `frontend/.../intake/intake_page.dart` | projects, items, middleware (rate limiter) | Unauthenticated public endpoint, so a security review is needed before any external code touches it. Writes items. |
| Board and list views | **CORE** (frontend) | `frontend/.../projects/board_page.dart`, `list_page.dart`, `item_card.dart` | items API | No backend of their own. |
| Dashboard, My Work, project Overview, Calendar | **NEEDS REFACTOR** (then plugin candidate: reports/views) | `features/dashboard/*` (361 lines), `frontend/.../dashboard/*` | items, projects, sprints | Data (read): about 15 direct `*gorm.DB` queries across items, sprints, activity, notifications, users, projects. Bypasses the services. |
| Daily digest: email + Slack webhook | **NEEDS REFACTOR** (Slack part is a plugin candidate) | `features/digest/digest.go`, `app/background.go`, `frontend/.../workspace/settings_page.dart` | workspaces, mail, config | Data (read): raw SQL on items, sprints, users, memberships, projects. The webhook URL is a column on `workspaces`. |
| API tokens (read, read_write, agent) | **CORE** | `features/tokens/*`, `middleware` | users | Data: api_tokens. The scopes idea can be reused for plugin scopes. |
| Import: Jira CSV, Jira wiki markup | **NEEDS REFACTOR** (plugin candidate) | `features/imports/*` (541-line service) | projects, items, sprints | Data (write): items, comments, sprints and import jobs, **written straight to the DB** (9 direct calls), not through item service rules. |
| Export: Jira-style CSV, JSON, Markdown | **PLUGIN CANDIDATE** | `features/exports/exports.go` (389 lines), `frontend/.../projects/data_actions.dart` | projects, items, users | Data (read only): items and comments via the services, plus two raw table reads (sprints, users). |
| Workspace and personal settings | **CORE** shell; sections are a natural UI slot | `workspaces/handler.go`, `frontend/.../workspace/settings_page.dart` (`_Card` sections) | workspaces, tokens, digest | |
| Mail (log, SMTP, Resend) | **CORE** (infrastructure) | `internal/mail/mail.go` | config | |
| Middleware: request id, CORS, device id, rate limit | **CORE** | `internal/middleware/*` | tokens, users, workspaces | |
| Demo seeding | Dev tool | `cmd/seed-demo` | everything | Useful as a model for the sandbox seed script (Phase 3). |

## Best 3 first plugin candidates

1. **Export formats (CSV, JSON, Markdown).** Read-only, self-contained (one 389-line file), already reached through per-project routes, and it reads only items, comments, projects and users. It needs exactly what the v0.1 Host gives (read access + route registration), so it is a low-risk proof that a real core feature can move out. Refactor needed: replace the two raw table reads with Host reads.
2. **Slack digest channel.** It talks to an outside service and has per-workspace settings (the webhook URL), which is the classic plugin shape. It exercises plugin settings, outbound HTTP and a schedule or event. The email digest stays in core; only "post the team summary to Slack" moves out. Refactor needed: move `slack_webhook_url` from `workspaces` to plugin settings, and give the core a "digest built" hook or a scheduler.
3. **Calendar view.** A small read-only report (`dashboard.Calendar`, about 50 lines, plus `calendar_page.dart`), and a good first test of a UI slot (sidebar nav entry + page). Refactor needed: rewrite its query against Host reads (items with due dates in a range).

The Phase 2 sample, **Time Tracker**, is new code and needs no core refactor. It only needs events (`item.status_changed`), plugin storage, routes and two UI slots.

## Extension points the core needs to expose

### Backend

| Extension point | Where it hooks into today's code |
| --- | --- |
| **Event bus**, fired **after commit**: `item.created`, `item.updated`, `item.status_changed`, `comment.created`, `sprint.started`, `sprint.completed` | `items/service.go` (create), `items/patch.go` (field changes, status), `items/comments.go` (`AddComment`), `sprints/service.go` (`Start`, `Close`). The activity log (`record()`) already sees every change and is the natural place to build events, but events must go out after the transaction commits. |
| **Read API** (items, projects, members), permission-scoped | Thin wrappers over the existing `items.Service`, `projects.Service` and `workspaces.Service` calls that already take a `*common.Actor`, returning stable SDK DTOs (not internal structs). |
| **Plugin routes** | A route group mounted inside the existing workspace-scoped group, so auth + `WorkspaceScope` + the Actor apply automatically. See the open question on the URL shape. |
| **Plugin key-value storage** | New table `plugin_kv(plugin_id, workspace_id, key, value jsonb, updated_at)`, added to `AutoMigrate`. |
| **Plugin settings** | New table `plugin_settings(plugin_id, workspace_id, values jsonb)`. Admin-only edits, checked against the plugin's declared schema. |
| **Registry and lifecycle** | Build the plugin list in `app.New` (next to `Extend`), call `Init` there, and call `Shutdown` from `StopBackground`. |
| **Manifest enforcement** | The registry compares each Host call, event subscription and route against `plugin.json` and refuses anything undeclared. |

### Frontend (Flutter)

| Slot | Where it hooks in today |
| --- | --- |
| Project tab | `projects/project_page.dart`: the hard-coded `projectTabs` map (line 22) and `switch (tab)` (line 52). The `/w/:ws/p/:key/:tab` route already takes any tab name. |
| Item detail side panel section | `items/item_page.dart`: the 320-px properties column (around line 263). |
| Workspace settings section | `workspace/settings_page.dart`: the list of `_Card` sections. |
| Sidebar nav entry (+ page route) | `workspace/shell.dart`: `_Sidebar` (line 137) and the mobile `NavigationDestination`s (line 107), plus a dynamic `GoRoute` in `app/router.dart`. |
| Plugin API client | Built on `core/api_client.dart` (dio), restricted to the plugin's own route prefix. |
| Theme tokens | Taken from `app/theme.dart` and copied into the SDK as plain values, so plugins never import core code. |

## Risks and coupling problems

1. **No event system today.** Notifications and activity rows are written inline, inside item transactions (`items/patch.go`, `comments.go`, `actions.go`). Events have to fire after commit, or plugins will react to changes that were rolled back. `patch.go` is 700 lines and changes status alongside many other fields, so `item.status_changed` must come from one well-defined place.
2. **The "extend" features use the database directly.** Dashboard (about 15 queries), digest (raw SQL), imports (writes that bypass item rules such as key generation and goal and sub-item rules) and exports (two raw reads) all hold a `*gorm.DB`. None of them can become a plugin until they go through a Host API. Imports also need a **write** API, which is out of scope for v0.1.
3. **Plugin-like settings live in core tables.** The Slack webhook and digest settings are columns on `workspaces`. Moving them needs a data migration.
4. **Permissions are scattered.** Role checks are inline in many services; there is no central policy. Plugin scopes need a new layer that maps scopes (for example `items:read`) to Actor capabilities. The token scopes (read, read_write, agent) are a useful pattern.
5. **Internal types leak.** `items.Item`, `ItemDTO` and others live in `internal/`. The SDK needs its own stable, versioned DTOs plus mapping code, with contract tests to stop drift.
6. **The frontend has no seams.** Tabs, routes and sidebar entries are hard-coded. Shared widgets (`core/widgets.dart`) and the theme are core files and must not be exported as-is.
7. **Compiled-in plugins run with full privileges.** "Touch only the Host" is enforced by import checks, the manifest and code review, not by a runtime sandbox. A compiled-in plugin could still use `net/http` or `os` directly. Real isolation (a separate process or WASM) is a later decision.
8. **Building plugins into core.** Compiled-in plugins mean the private build must pull in each plugin's Go module and Dart package. That works for the Slate_private CI, but external developers will only ever build against the sandbox.
9. **The public intake form is unauthenticated** and writes items. Keep it in core until there is a reviewed write API.
10. **Attachments are on local disk** with no storage abstraction, so plugins cannot store files in v0.1.

## Open questions before Phase 2

1. **Plugin route URL.** The brief says `/api/v1/plugins/{pluginId}/...`. All Slate data is workspace-scoped, so the recommendation is `/api/v1/workspaces/:ws/plugins/{pluginId}/...`, which reuses existing auth and workspace checks. Which do you want?
2. **Feature flag.** Proposed: env var `PLUGINS=time-tracker` (comma-separated, empty by default), read in `config.go`.
3. **Schema changes.** Is it OK to add the two new tables (`plugin_kv`, `plugin_settings`) through `AutoMigrate` on this branch?
4. **Time Tracker permissions.** Should members only start and stop their own timers, with admins seeing everyone's totals?

## Appendix: where the core wiring lives (Phase 2, maintainers only)

This document stays in Slate_private: it describes core internals and is **not** copied to Slate_dev.

| Piece | File |
| --- | --- |
| Event bus | `backend/internal/events/bus.go` |
| Event emission | `backend/internal/features/items/events.go` (plus hooks in `service.go`, `patch.go`, `comments.go`), `backend/internal/features/sprints/service.go` |
| Registry, host, storage, HTTP mount | `backend/internal/plugins/` (`available.go` lists compiled-in plugins) |
| Tables | `plugin_kv`, `plugin_settings` (`backend/internal/database/database.go`) |
| Feature flag | `PLUGINS` in `backend/internal/config/config.go` |
| Flutter registry and slots | `frontend/lib/core/plugins.dart`, plus slot hooks in `item_page.dart`, `project_page.dart`, `settings_page.dart`, `shell.dart`, `app/router.dart` |
| End-to-end test | `backend/internal/app/plugins_test.go` |

To compile in a new plugin:

1. Add its module to `backend/go.mod` (`require` + `replace`) and to `available.go`.
2. Add its Flutter package to `frontend/pubspec.yaml` and register it in `frontend/lib/core/plugins.dart`.
