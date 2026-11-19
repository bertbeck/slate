# SLATE · Product Specification (v1)

> Working name **Slate** — a clean slate. Rename freely; the Go module is `slate`, the Flutter project is `slate`.

A project manager that is simpler than Jira, ClickUp and TaskPanzer and still does the things a small software team actually needs: sprints of any length, points, tasks, bugs, features, goals, suggestions, issues, deficiencies, project overviews, invitations, dashboards, and, for teams that want it, opt-in check-ins with private performance summaries.

Written 9 Oct 2026 from a tour of Bert's TaskPanzer workspace (`bettyboulder.taskpanzer.com`), ClickUp and Jira experience, and the conventions used in `~/projects/confidence` and `~/projects/world_problems`.

Updated 20 Oct 2026: added §10 (check-ins, performance, agent ingestion, prompts); Jira import/export and Jira mode moved to §11 (later versions, not built now).

---

## 1. Why another project manager

| Tool | What it gets right | Where it fails a small team |
|---|---|---|
| **Jira** | Sprints, points, velocity, boards, a huge ecosystem | Issue types, schemes, workflows and permissions are configured, not used. Nobody on a 3-person team understands their own Jira. |
| **ClickUp** | Everything in one place; many views; goals with targets | Spaces → Folders → Lists → Tasks → Subtasks, 15 ClickApps, custom fields everywhere. The hierarchy is the product. |
| **TaskPanzer** | Clean, fast, approachable; good dashboard tiles (overdue, blocked, workload, mentions, due today); "Requires verification"; intake Forms; AI daily brief; Work Dashboard with activity trend and top performers | No real sprint management (one "Sprint Health" tile, no sprint pages). Too many unrelated modules in the sidebar (Workflows recorded by a Chrome extension, Secret Notes, Forms, Groups, Clients). The task form has 7 T-shirt sizes, 8 types, "Platform", "Components", "Affected links" — three separate ways to classify one task. Projects are created through a 5-tab wizard (Details / Team / Timeline / Auto-Assign / Configuration). |

**Slate's thesis:** one kind of thing (an *item*), one place it lives (a *project*), one way to plan it (a *sprint*), one page that tells you what to do today (*My Work*), and one page that tells the owner how the project is going (*Overview*). Everything else is a filter or a report over those four things.

## 2. Principles (the mandate)

1. **Everything is an item.** Task, bug, feature, goal, suggestion, issue and deficiency are one table and one form with a `kind` switch. A suggestion becomes a feature by changing its kind; nothing is re-entered.
2. **Flat hierarchy.** Workspace → Project → Item (→ optional sub-items, one level). No spaces, folders, lists, epics, boards-as-objects or custom issue types.
3. **One workflow for everyone.** Five statuses (`backlog · todo · doing · review · done`) plus two flags (`blocked`, `needs_verification`). Projects cannot invent statuses in v1.
4. **Sprints of any length.** A sprint is a date range with a goal. One active sprint per project. Points are optional integers; velocity and burndown come for free when you use them.
5. **Zero configuration to start.** Create a workspace, name a project, add an item. Every project ships with the same statuses, priorities and dashboards. Settings exist only for things that differ between teams (point scale, sprint length default, verification on/off, check-ins on/off).
6. **Keyboard and quick-add first.** `C` creates, `/` searches, `⌘K` runs any command. Quick-add parses `Fix login redirect #bug !high @rudra 3pts ~sprint`.
7. **Honest numbers.** Progress is points done ÷ points planned when points exist, else items done ÷ items. No composite "productivity scores" and no confetti. Individual figures and leaderboards are **off by default** and are a per-project option: a project lead can turn on check-ins, private performance summaries, and a ranking that is either lead-only or visible to the whole team (for example, to reward a top performer), per §10. Every number states what it counts.
8. **Open doors.** Markdown and JSON export of any project, a REST API with personal tokens, and an MCP connector (§10.15) so AI tools (Claude, Codex, Cursor) can read and update items within limits the token scope enforces.

## 3. Concepts

### 3.1 Workspace
The account boundary (e.g. "Betty"). Has members, projects, and settings. A user may belong to several workspaces; the app remembers the last one.

### 3.2 Users, roles, invitations
- **No passwords.** Magic link by email + Google sign-in (same as Confidence/Solvable).
- Workspace roles: `owner` (billing, delete workspace), `admin` (manage members, projects, settings), `member` (create/edit items, run sprints), `guest` (read + comment + submit suggestions/issues on projects they are invited to).
- **Invitation flow:** admin enters email(s) + role → invitation row with token, 7-day expiry → email with link → recipient signs in with that email (magic link or Google) → membership created, invitation marked accepted. Pending invitations are listed and can be resent or revoked. A guest invitation can be scoped to specific projects.
- Project membership is implicit for members and admins (all projects) unless a project is marked **private**, in which case it has an explicit member list. Guests are always explicit. A project with check-ins turned on also uses an explicit roster (§10.2).

### 3.3 Project
`name, key (3–6 upper letters, e.g. BAG), description (markdown), color, status (active · paused · done · archived), lead, sections[] (free strings e.g. Frontend, Backend, API), settings { points_scale: fibonacci|linear|hours|none, default_sprint_days: 14, verification_required: bool, checkins: {…} }`. The `checkins` settings are defined in §10.2 and are off by default.

Items are numbered per project: `BAG-42`. The key is stable; renaming the project does not change it.

### 3.4 Item (the one table)
| Field | Notes |
|---|---|
| `kind` | `task · bug · feature · goal · suggestion · issue · deficiency` — see §3.5 |
| `title`, `description` (markdown) | Description editor is plain markdown with a toolbar; images paste inline. |
| `status` | `backlog · todo · doing · review · done`. `done_at` set on transition. |
| `blocked`, `blocked_reason` | A flag, not a status, so a blocked item keeps its column. |
| `needs_verification`, `verified_by`, `verified_at` | Done items with the flag show a "Verify" button for QA. Project-level setting can default the flag on for bugs. |
| `priority` | `urgent · high · medium · low` (default medium). |
| `points` | nullable int. Scale enforced by project setting (fibonacci 1 2 3 5 8 13 21, linear 1–10, `hours` where points are budgeted hours and tickets are sized 4 or 8 (§10.2), or none). |
| `assignee_id`, `reporter_id` | One assignee. "Pairing" is a sub-item each. |
| `sprint_id` | nullable. |
| `parent_id` | one level only; a goal's children are the items that count toward it. |
| `section` | string from the project's sections list (TaskPanzer's "Section"). |
| `labels[]` | free-form, workspace-scoped, colored. |
| `due_date`, `start_date` | nullable. |
| `links[]` | `{url, label}` — TaskPanzer's "affected links", generalised. |
| `severity` | bugs/deficiencies only: `s1 · s2 · s3 · s4`. |
| `votes` | suggestions/issues only: count + voter list. |
| `source` | `app · form · api · jira` — where it came from (`jira` is set by the existing Jira CSV import). |
| `jira_key` | nullable; set by the existing Jira CSV import (§11.1), otherwise unused. |
| `position` | manual ordering within a column/list. |

Plus: comments (markdown, @mentions), attachments (images/PDF/docx ≤10 MB, stored on local disk or S3-compatible bucket by env), watchers, activity log (every field change, who, when, old → new).

### 3.5 What each kind means (and what is different about it)
- **task** — plain work. Default kind.
- **bug** — something broken. Has `severity`, defaults `needs_verification` on if the project says so, template description with *Steps / Expected / Actual*.
- **feature** — user-visible capability. May have sub-items. Appears on the roadmap view.
- **goal** — an outcome with a target date. Progress = points (or count) done among its children. Goals never go in a sprint; their children do. Shown on the project Overview and the Goals page.
- **suggestion** — an idea from anyone (members, guests, or the public intake form). Has votes. Lives in the **Inbox** until triaged: *accept* (becomes feature/task), *later*, or *decline* with a reason.
- **issue** — a problem report from a user/customer/stakeholder (not yet confirmed as a bug). Inbox → triage → becomes bug or task or declined.
- **deficiency** — known shortfall / tech debt / quality gap that is not a bug (e.g. "no retry on upload", "no test coverage on auth"). Has `severity`. Shown on the Overview as the *debt register* so it never silently disappears.

Kinds that start in the Inbox (suggestion, issue) default to status `backlog` and are excluded from sprint planning until accepted.

### 3.6 Sprint
`project_id, name ("Sprint 7" auto), goal, start_date, end_date (any length ≥ 1 day), state (planned · active · closed), planned_points (snapshot at start), completed_points (snapshot at close)`.

Rules:
- One `active` sprint per project; starting a sprint while one is active is refused with `conflict`.
- Items are committed by setting `sprint_id`; the **Planning** panel shows backlog on the left, sprint on the right, with a running points total vs. the team's average velocity (last 3 closed sprints).
- **Close** shows unfinished items and offers: *move to next sprint* (created on the spot with the same length), *back to backlog*, per item or all. Velocity is recorded from `completed_points`.
- **Burndown** = planned points minus points done, per day, computed from the activity log (no nightly job). **Sprint health** = (points done ÷ planned) vs (days elapsed ÷ total days): *ahead · on track · behind · at risk*.
- Sprints can also be **workspace-level** (`project_id = null`) for a small team that runs one cadence across all projects. Items from any project may join. Project burndowns still filter by project.
- **Commitment snapshot.** On `start`, each assignee's committed points are recorded in `sprint_commitments (sprint_id, user_id, points, item_count)`, so reassigning an item mid-sprint does not change what a person was committed to. Items added after the start count toward delivered points and are flagged "added mid-sprint", so a completion rate above 100% is shown as it is. The snapshot feeds the per-person figures in §10.

### 3.7 Views (all the same data)
| View | What it is |
|---|---|
| **My Work** (home) | Tiles: Overdue · Due today · Blocked · Waiting on me (review/verification) · Mentions · Active sprint health. Lists: Next up (assigned, by priority then due), Inbox items I should triage (admins/leads). TaskPanzer's *My Focus* done right. |
| **Project → Overview** | Progress bar, active sprint card with burndown, goals with progress, open bugs by severity, debt register, recent activity, members. This is the "project overview" the user asked for. When check-ins are on, the project lead also sees the Team and Members panels at the top (§10.5). |
| **Project → Board** | Kanban by status. Swimlanes optional by assignee or kind. Drag to change status/position. Filter chips: kind, assignee, label, sprint, priority, section. |
| **Project → List** | Dense table, sortable, same filters, inline edit of status/assignee/points/priority/due. Bulk select → move to sprint, set label, set assignee. |
| **Project → Sprints** | Active sprint board (board filtered to sprint) + Planning + Closed sprints with velocity chart. |
| **Project → Goals** | Goals as cards with progress, target date, children. |
| **Project → Inbox** | Suggestions and issues awaiting triage, sorted by votes then age. One-click accept/later/decline. |
| **Project → Me** (check-ins on) | Your check-in sheet, your prompts and replies, and your own performance summary (§10). |
| **Workspace → Dashboard** | Cross-project: overdue, blocked, sprint health per project, workload (open points per person, "overloaded" > 1.5× median), activity trend (items touched per day, last 30), stale items (no activity 7+ days). |
| **Workspace → People** | Members, roles, pending invitations, each person's open items and points. |
| **Calendar** | Items by due date, sprints as bands. Month only. |
| **Search** | `/` anywhere: items across projects, by key, title, text. |

No Gantt, no docs/wiki, no whiteboards, no chat in v1 (ClickUp has them all; that is the point). Time is recorded only as optional hours inside a check-in (§10), never with timers.

### 3.8 Intake form (public)
Each project can enable a public URL `/intake/<token>` showing a two-field form (title, description, optional email, optional screenshot) that creates a `suggestion` or `issue` with `source = form`. Rate-limited by IP. This replaces TaskPanzer's Forms module with one purpose-built page.

### 3.9 Notifications
In-app only in v1 (bell with unread count): assigned to you, mentioned, your item commented, item you watch changed status, verification requested, invitation accepted. Daily email digest (opt-in, 8:00 workspace time): what's due today, overdue, blocked, and yesterday's changes — the *Daily Brief* with no AI needed. Slack webhook per workspace (optional) receives the same digest — this feeds Bert's standup automation.

### 3.10 Jira import / export
**Already built, now frozen.** The first build (9 Oct 2026) already contains Jira CSV import (dry-run → confirm) and a Jira-layout CSV export. They stay as they are and are not extended. Live Jira sync (Jira mode) is deferred. The design of both is kept in §11.1 and §11.2.

### 3.11 Markdown, JSON & API for AI tools
- **Export project as Markdown** — `PROJECT.md` with overview, goals, active sprint, and every open item grouped by status; exactly the file Bert likes to hand to an AI tool or a developer.
- **Export project as JSON** — items, sprints, comments, attachments as URLs. `DELETE /me` exports this data first.
- **Personal API tokens** (Settings → API) — scoped to a workspace, with scope `read`, `read_write`, or `agent` (§10.15.2: read plus check-in import, comments, the blocked flag, reports and prompts; it cannot change points, status, assignee or verification). Every endpoint in §5 works with `Authorization: Bearer slate_…` within the token's scope. The token's name appears in the activity log ("Claude via token 'cowork'"). This is how an AI agent can create a task, move it, or read the sprint.

## 4. Innovations (each is small, each earns its place)

1. **Everything is an item** — one form, one table, a `kind` switch; suggestions and issues graduate into features and bugs with their history intact.
2. **Quick-add grammar** — `Title #kind !priority @person Npts ~sprint +label` parsed client-side with a live preview chip row; also accepted by the API as `POST /items/quick`.
3. **Sprint autopilot** — Planning shows "you usually finish 21 points" and shades the plan amber when you exceed it; Close offers one-click carry-over to a new sprint of the same length; velocity is recorded automatically.
4. **Blocked and Needs-verification as flags, not columns** — the board stays five columns forever; blocked items get a red edge, verification-pending items a shield icon, and both show up on My Work for the right person.
5. **Inbox with votes and triage** — a public intake link per project; outsiders submit, members vote, the lead accepts/declines in one click; accepted items carry their votes as a "demand" signal.
6. **Debt register** — deficiencies are first-class, severity-rated, shown on the Overview, so quality gaps compete for sprint space with features instead of living in someone's head.
7. **Daily Brief without AI** — a deterministic digest (due, overdue, blocked, changed yesterday, sprint health) by email and Slack webhook; an LLM summary can be layered on later behind `BRIEF=auto` like the Guide in Confidence.
8. **Markdown export + API tokens** — the project is always one click from a `PROJECT.md` and one token from being driven by Claude/Codex; the activity log names the tool that acted.
9. **Stale-item nudge** — items with no activity for 7 days (configurable) surface on the workspace dashboard with a *Still relevant?* action: keep · backlog · close.
10. **Honest progress** — points-weighted when points exist, counts otherwise, and the UI says which one it is using.
11. **Check-ins with private performance** (opt-in per project, §10) — standup reports tied to tickets with optional hours, Slack replies, an over-budget nudge, private per-person summaries, a lead-only ranking (or team-visible by setting), and an agent door that reports but never decides.

Deliberately **not** built: time tracking beyond optional check-in hours (§10), Gantt, docs, chat, whiteboards, custom statuses, custom fields, automations builder, recorded workflows, secret notes, clients, groups, multiple assignees, recurring tasks. Live Jira sync is deferred and the existing Jira import/export is frozen (§11). Each is a v2 candidate only if a real user asks.

## 5. API (REST, `/api/v1`)

**Paths:** the first build scoped routes under `/api/v1/workspaces/:ws/…`; `docs/API.md` is the source of truth for exact paths, and the sketches below omit that prefix in places.

Conventions (see `CONVENTIONS.md`): JSON; `{"error":{"code","message"}}`; lists `{"data":[…],"page":{…}}`; `X-Device-Id` on every request; `Authorization: Bearer <jwt | slate_token>`; ids are UUIDs; timestamps RFC 3339 UTC; all item endpoints are workspace-scoped through the project.

```
POST   /auth/magic-link            {email}                       → 204 (dev: returns dev_link)
POST   /auth/verify                {token}                       → {token, user, workspaces}
POST   /auth/google                {id_token}                    → {token, user, workspaces}
GET    /me                                                       → user + memberships
PATCH  /me                         {name, avatar_url, timezone}
DELETE /me                                                       (export then delete)
GET    /me/export                                                → JSON of everything the user owns

POST   /workspaces                 {name}
GET    /workspaces/:ws
PATCH  /workspaces/:ws             {name, slack_webhook_url, digest_hour, timezone}
GET    /workspaces/:ws/members
PATCH  /workspaces/:ws/members/:user  {role}
DELETE /workspaces/:ws/members/:user
POST   /workspaces/:ws/invitations {emails[], role, project_ids[]}
GET    /workspaces/:ws/invitations
POST   /workspaces/:ws/invitations/:id/resend
DELETE /workspaces/:ws/invitations/:id
POST   /invitations/accept         {token}                       (after sign-in)
GET    /workspaces/:ws/dashboard                                 → tiles + lists (§3.7)
GET    /workspaces/:ws/labels · POST · PATCH /:id · DELETE /:id
GET    /workspaces/:ws/tokens · POST {name, scope: read|read_write|agent} → {token once} · DELETE /:id
GET    /workspaces/:ws/search?q=

POST   /workspaces/:ws/projects    {name, key, description, color, sections[], settings}
GET    /workspaces/:ws/projects
GET    /projects/:p                                              (p = id or key)
PATCH  /projects/:p
DELETE /projects/:p                                              (archive; hard delete only by owner with ?confirm=KEY)
GET    /projects/:p/overview                                     → progress, sprint, goals, bugs by severity, debt, activity, members
GET    /projects/:p/members · POST {user_id} · DELETE /:user     (private projects / guests / check-in roster)
GET    /projects/:p/export.md
GET    /projects/:p/export.json
POST   /projects/:p/intake         {enabled}                     → {url}
POST   /intake/:token              {title, description, email?, kind: suggestion|issue, attachment?}  (public, rate-limited)

GET    /projects/:p/items?status=&kind=&assignee=&sprint=&label=&priority=&section=&q=&parent=&sort=&page=&size=
POST   /projects/:p/items          {kind, title, …}
POST   /projects/:p/items/quick    {text}                        (quick-add grammar)
GET    /items/:key                                               (BAG-42) → item + children + comments + activity
PATCH  /items/:key                 any mutable field; status transitions write activity
POST   /items/:key/move            {status, position, sprint_id?}  (board drag; one call)
POST   /items/:key/verify          → verified_by/at
POST   /items/:key/vote · DELETE
POST   /items/:key/triage          {action: accept|later|decline, kind?, reason?}
POST   /items/:key/watch · DELETE
GET    /items/:key/comments · POST {body} · PATCH /:id · DELETE /:id
POST   /items/:key/attachments     multipart → {id, url, name, size}
DELETE /attachments/:id
POST   /projects/:p/items/bulk     {keys[], patch:{sprint_id|status|assignee_id|labels|priority}}

GET    /projects/:p/sprints        (and /workspaces/:ws/sprints for workspace-level)
POST   /projects/:p/sprints        {name?, goal, start_date, end_date}
GET    /sprints/:id                                              → sprint + items + burndown[] + health
PATCH  /sprints/:id
POST   /sprints/:id/start                                        (also writes sprint_commitments)
POST   /sprints/:id/close          {carry: next|backlog, per_item?: {key: next|backlog}}
GET    /projects/:p/velocity                                     → last N closed sprints {planned, completed}

GET    /me/notifications?unread=  · POST /me/notifications/read {ids[]|all}
GET    /projects/:p/activity?page=
```

Check-ins, performance, reports, prompts and the Slack endpoints are in §10.10, §10.15 and §10.16. The Jira CSV import/export endpoints from the first build (`/projects/:p/imports/jira`, `/imports/:id`, `/projects/:p/export.csv`) are described in §11.1.

Rate limits: 60 req/min per token for public intake; 600 req/min per user otherwise. All list endpoints page at `size ≤ 200`.

## 6. Data model (Postgres, GORM, migrations in code)

```
users            id, email (unique, lower), name, avatar_url, timezone, created_at
devices          id, user_id, device_id (X-Device-Id), last_seen
magic_links      token_hash, email, expires_at, used_at
user_identities  user_id, provider (slack; others later), external_id, confirmed_at      PK(user_id, provider)
workspaces       id, name, slug, slack_webhook_url, digest_hour, timezone, created_at
memberships      workspace_id, user_id, role, created_at            PK(workspace_id,user_id)
invitations      id, workspace_id, email, role, project_ids jsonb, token_hash, expires_at, accepted_at, invited_by
api_tokens       id, workspace_id, user_id, name, scope (read|read_write|agent), token_hash, last_used_at
projects         id, workspace_id, key (unique per ws), name, description, color, status, lead_id, sections jsonb, settings jsonb, intake_token, next_item_number, archived_at
project_members  project_id, user_id, role_in_project (lead|member) null, acknowledged_at null   (private projects, guests, check-in rosters)
labels           id, workspace_id, name, color
sprints          id, workspace_id, project_id null, number, name, goal, start_date, end_date, state, planned_points, completed_points, started_at, closed_at
sprint_commitments  sprint_id, user_id, points, item_count                                   PK(sprint_id, user_id)
items            id, project_id, number, key (generated BAG-42, unique), kind, title, description, status, blocked, blocked_reason, needs_verification, verified_by, verified_at, priority, points, severity, assignee_id, reporter_id, sprint_id, parent_id, section, due_date, start_date, links jsonb, source, jira_key null, position, done_at, created_at, updated_at, last_activity_at
item_labels      item_id, label_id
votes            item_id, user_id
watchers         item_id, user_id
comments         id, item_id, author_id, body, source (app|slack_import|api), source_ref null, created_at, edited_at
attachments      id, item_id, uploader_id, name, size, mime, path, created_at
activity         id, workspace_id, project_id, item_id, actor_id, actor_token_id null, action, field, old jsonb, new jsonb, created_at
notifications    id, user_id, kind, item_id, actor_id, read_at, created_at
```

The tables for check-ins, check-in items, performance notes, reports and prompts are defined in §10.9, §10.15.4 and §10.16.8. `import_jobs` (the Jira CSV import record) exists from the first build and is described in §11.1.

Indexes: `items(project_id, status)`, `items(assignee_id, status)`, `items(sprint_id)`, `items(last_activity_at)`, `activity(item_id, created_at)`, `activity(workspace_id, created_at)`, full-text `items(title, description)` via a generated tsvector column.

Burndown and velocity are computed on read from `activity` (status→done with points at that moment) and cached in memory for 60 s; no scheduled job except the daily digest (a goroutine ticker checked every minute against `digest_hour`). §10 adds signal checks and prompts to the same ticker.

## 7. Frontend (Flutter, web + iOS + Android)

### 7.1 Navigation
Left rail (collapsible, icons+labels): **My Work · Projects · Dashboard · People · Calendar**, then the current project's tabs when inside one: **Overview · Board · List · Sprints · Goals · Inbox**, plus **Me** when check-ins are on. Top bar: workspace switcher, search (`/`), bell, `+ New` (`C`), avatar. Mobile: bottom nav with My Work · Board · New · Search · More.

### 7.2 Screens (feature folders)
`auth` (sign-in, verify, invitation accept) · `workspace` (switcher, create, settings, people, invitations, tokens) · `my_work` · `dashboard` · `projects` (list, create — one screen, three fields) · `overview` · `board` · `list` · `items` (detail panel, create sheet, quick-add bar, comments, attachments, activity) · `sprints` (active, planning, close dialog, velocity) · `goals` · `inbox` · `calendar` · `search` · `notifications` · `intake` (public page, no auth) · `checkins` (join notice, check-in sheet, Me page, prompt history) · `performance` (lead Team and Members panels, member detail, report export) · `reports` (latest standup summary and history, lead only).

### 7.3 Item detail
Opens as a right-side panel on desktop (board/list stay visible) and a full page on mobile. (The first build uses a full page at `/w/:ws/i/:key` at every size; see HANDOFF Decisions.) Top: key, kind chip (click to change), title (inline edit). Left: description, sub-items, comments. Right: status, assignee, priority, points, sprint, section, labels, dates, links, flags, watchers. Bottom: activity. Every field saves on change (optimistic, with undo toast).

### 7.4 Design
Material 3, Inter (google_fonts), one accent color per workspace (default indigo), neutral greys, status colors fixed (backlog grey · todo blue · doing amber · review purple · done green), blocked = red left edge, kinds have icons not colors. Density: comfortable on desktop, no card taller than 72 px on the board. Light and dark themes. Empty states explain the one next action.

## 8. Non-functional
- Response time: list/board ≤ 300 ms at 10k items per project (indexes above, pagination, `select` only needed columns).
- Web build served by the Go binary under `/` with `/api/v1` beside it (one deploy, like betty).
- Attachments on disk at `ATTACHMENTS_DIR` by default; S3-compatible when `S3_BUCKET` is set.
- Backups: Postgres only; attachments directory is the only other state.
- Tests: backend unit tests for sprint rules, sprint commitments, quick-add parser, burndown math, role checks, and (Phases 8–8c) performance signals, import idempotency, token scope enforcement, prompt limits; one HTTP journey test (sign-in → workspace → project → items → sprint start → move → close → export). Flutter: cubit tests for board moves and quick-add parsing; widget test for the item panel.

## 9. Build phases (what Sonnet should ship, in order)
1. **Skeleton** — repo layout, Makefile, config, DB, auth, users, workspaces, memberships, invitations, tokens, Flutter shell with sign-in and workspace switcher.
2. **Items** — projects, items CRUD, labels, comments, attachments, activity, item panel, board, list, quick-add.
3. **Sprints** — sprint CRUD, start/close with carry-over, commitment snapshot, planning, burndown, velocity, sprint health; My Work.
4. **Kinds** — goals with progress, inbox with votes/triage, public intake, deficiencies on Overview, verification flow.
5. **Dashboards** — project Overview, workspace Dashboard, People, Calendar, notifications, daily digest (email + Slack).
6. **Doors** — JSON export and Markdown export. (Personal API tokens are built in Phase 1. A Jira CSV import/export also exists from the first build and is frozen, §11.)
7. **Polish** — search, keyboard shortcuts, ⌘K palette, mobile layout, dark theme, empty states, analyzer clean, tests green.
8. **Check-ins & performance** — §10.1–10.14 (check-ins, signals, Team and Members panels, member summaries, visibility setting, weekly report, Slack `/slate checkin`).
8b. **Agent & connector ingestion** — §10.15 (import endpoint, `agent` scope, reports, `slate-mcp`).
8c. **Prompts & follow-ups** — §10.16 (Slack DMs and replies, small-model extraction, limits, optional ticket comment).

**Status:** Phases 1–7 exist from a first build on 9 Oct 2026 (see `docs/HANDOFF.md`; the frontend has not yet been compiled). **Remaining order:** compile and fix the frontend, then 8, 8b, 8c, then the unfinished Phase 7 items. Each phase ends with the acceptance walk-through in `BUILD-PROMPT.md` (Phases 8–8c have theirs in §10).

## 10. Check-ins & performance (Phases 8–8c, per-project, opt-in)

> **Extends §2.7 and §4.** By default Slate has no public individual productivity scores, no public leaderboards, and no time tracking. This section adds a narrow, per-project, opt-in version: **check-ins with optional hours**, **private performance summaries**, and a ranked **Members panel** (10.5) whose visibility is a project setting: the project lead only (default), or the whole project team (for example, to run sprint rewards). It does **not** add composite scores, timers, screenshots, or activity monitoring. When this section is off (the default), Slate behaves as in the rest of this spec.

### 10.1 Why

Teams that report on a schedule (daily in Slack, twice a week, a weekend call) lose the evidence the moment the message scrolls away. Slate keeps the check-in attached to the tickets it is about, so that three questions can be answered from data instead of impression:

1. Is this person delivering what they committed to?
2. Is the time reported in proportion to the work shipped?
3. Did they raise blockers, or did the system have to catch them?

Tickets and their budgets are the evidence. Hours are context.

### 10.2 Project settings (the only new settings)

`projects.settings.checkins`:

| Setting | Values | Default |
|---|---|---|
| `enabled` | bool | false |
| `cadence` | `daily` · `weekdays` (with `days: [tue, thu]`) · `custom` | `daily` |
| `hours` | `off` · `optional` · `required` | `off` |
| `weekly_hours_target` | number or null (e.g. 8) | null |
| `over_budget_nudge` | bool | true |
| `rubric` | markdown, shown to every member | empty |
| `performance_visibility` | `lead_only` · `team` (who can see the ranking, see 10.5) | `lead_only` |
| `require_acknowledgement` | bool (members must click "I understand" on the join notice) | false |

Plus one new value for `points_scale`: **`hours`**. Tickets are sized 4 or 8 (configurable list), and **points equal budgeted hours**. Everything that works on points (sprint planning, burndown, velocity, "committed vs completed") works unchanged.

Two groups with different rules (e.g. students: Tue/Thu + weekend meeting, 8 h/week target; contractors: daily, hours required) are simply two projects with different settings.

**Roster.** When `enabled` is true, the project uses an explicit member list (the `project_members` table, normally used only for private projects and guests). The roster is who is expected to check in, who appears in the Members panel and the Team summary, and who counts toward the "fewer than 3 members" rule in 10.5. The lead is `projects.lead_id`; the lead is also on the roster with `role_in_project = lead` and is not ranked or counted in team averages. Workspace owners and admins can view the lead panels without being on the roster.

### 10.3 Check-ins

A **check-in** is one person's report for one day (or one meeting).

- `kind`: `post` (the Slack/app report) or `meeting` (attendance at a call, e.g. the weekend Meet).
- Per **open item** the person holds (status `doing` or `review`, plus anything they touched): a progress note, `blocked` yes/no, `need help` yes/no, and, if `hours` is on, hours spent on that item.
- Optional **day total hours** when per-item hours are `off` but the project wants a daily number.
- Marking `blocked` or `need help` sets the item's `blocked` flag (with the note as `blocked_reason`) and shows it on the lead's My Work. This is the fast path that was missing when blockers went unreported.

**Entry points (same data, three doors):**
1. **In app:** a "Check in" sheet listing the person's open items, one line each.
2. **Slack:** `/slate checkin` opens a modal with the same list; submitting posts a summary to the project's channel and writes the check-in. Slack users are matched to Slate users by email.
3. **API:** `POST /projects/:p/checkins` with a personal token, so an agent or script can file it.

Teams keep reporting where they already do. Slate is the system of record, not a new place to go.

**Attendance** is derived: expected check-ins come from `cadence`; a check-in (or a `meeting` row marked present) satisfies a slot. A lead can mark meeting attendance by hand for everyone present.

### 10.4 Signals (computed, never typed in)

| Signal | Rule | Who is told |
|---|---|---|
| **Over budget** | `hours_logged` on an item > 1.25 × its budget (points under the `hours` scale) | assignee ("Over budget. Stuck? Flag it."), once |
| **Well over budget** | > 1.5 × budget | lead, on My Work and the project Overview |
| **Silent in doing** | item in `doing` with no activity and no check-in note for 3 days | assignee, then lead after 2 more days |
| **Missed check-in** | an expected slot passes with none filed | assignee next time they open Slate; counted in the summary, not pushed to the lead as an alert |
| **Hours below target** | week's logged hours < 50% of `weekly_hours_target` | shown in the summary only |

Thresholds are constants for now (decision recorded in `HANDOFF.md`), not settings.

### 10.5 Views and permissions

| View | Who sees it | Contents |
|---|---|---|
| **My Performance** (`Project → Me`) | the person only | Their own summary (below), every number linked to the items behind it |
| **Team member summary** | project **lead** (and workspace owner/admin) | The same summary for any one member |
| **Team summary** | all project members, **no names** | Burndown, delivered vs committed, average hours vs target, blocked-item age. Hidden when the team has fewer than 3 members, so it cannot identify an individual |

**Lead Overview.** For the project lead (and workspace owner), the project **Overview** (§3.7) opens with two extra panels above the usual content, so the numbers are in front of you every time you open the project:

- **Team panel:** sprint health and burndown, delivered vs committed over the last 4 sprints, average hours vs target, check-in attendance rate, items over budget, blocked and stale items with their age, open bugs by severity.
- **Members panel:** one row per member with their individual statistics (the ranked table described below). Each row opens that member's full summary.

With `performance_visibility = lead_only` (default), members and guests see the standard Overview plus the no-names Team summary. The Members panel is absent for them and its endpoint returns `forbidden`. On mobile the panels stack, Team first.

**Members panel (the leaderboard), two modes set by the project lead:**

- **`lead_only` (default):** visible only to the project lead (and the workspace owner). A member's own page never shows their rank or anyone else's.
- **`team`:** every project member sees the ranking, for uses such as a sprint reward ("top performer takes Friday afternoon off"). Members see a **reduced view**: rank, name, delivered points and commitment rate (`completed / committed` with the percentage). Each member's own row is highlighted, and their Me page shows their position (for example, "3rd of 6"). Hours, attendance, over-budget counts, blocked days and the member detail pages stay lead-only. Guests never see it. The ranking can be shown for any sprint, including a closed one (`sprint=`), so the winner of a sprint is always recomputable from the data. Slate shows the ranking and nothing more: no badges, no confetti, and no reward logic. What the reward is, and who decides, stays with the lead.

- One row per member, ranked by **points completed in the selected period** (default: current sprint; also last 4 weeks and whole project). Under the `hours` scale this is hours of ticketed work delivered.
- Columns beside the rank, so a position is never shown without its context: committed points, `completed / committed`, hours logged vs target, check-ins filed vs expected, items over budget, sized-and-ready tickets assigned, and days items spent blocked on someone else.
- **Ties:** members whose completed points differ by less than one ticket size (e.g. under 4 on the 4/8 scale) share a rank, so a one-ticket gap does not read as a ranking.
- Two headline KPIs sit side by side at the front of every row: **delivered points** (the member's total progress on the project) and **commitment rate** (`completed / committed` with the percentage, e.g. `12 / 16 · 75%`, which shows how well they meet what was assigned). Rank is by delivered points by default. Clicking the commitment-rate header re-ranks by it, and any other column header re-sorts too. The sort in use is stated on the page.
- Tickets are assigned and sized by the lead, so members cannot choose easier work. The ranking is therefore only as fair as the assignment: the "sized-and-ready tickets assigned" and "days blocked on someone else" columns sit beside every rank so unequal loads are visible. When loads are roughly equal, the two KPIs agree; when they differ, read them together.
- No composite score, no letter grade, no color rating, no rank history stored, and no "movement" arrows. The ranking is recomputed from the data each time it is opened.
- Every row links to the member summary and from there to the tickets behind the numbers.
- Viewing the Overview, the Members panel, or a member's detail page is not logged.

**Individual summary** (per week and per sprint, with the trend over the project's life):

- Delivered points, and commitment rate shown as `completed / committed` with the percentage (e.g. `8 / 16 · 50%`), never the percentage alone
- Items completed, with the sizes (4/8) of each
- Hours logged vs `weekly_hours_target`
- Check-in attendance: slots expected, slots filed, meetings attended
- Items over budget (count, with links)
- Blockers raised by the person vs. blocked/stale items the system had to catch
- Median time in `review` if the project uses the review status
- Work that exists but is not on a board is **not** counted, which is why every piece of work should be a ticket (see 10.7)

There is **no composite score, no letter grade, and no red/green rating.** The summary is a table of facts, each stating what it counts, per §2.7 ("honest numbers").

**No view log:** Slate does not record when a lead opens a summary or the Members panel. What members can rely on is the join notice (10.7), which states what is tracked and who can see it.

### 10.6 Weekly report (for grading or one-on-ones)

`GET /projects/:p/performance/:user/report?from=&to=&format=md|csv|pdf`

Lead or the person themselves. Contains the rubric text, the week-by-week table above, and a list of the items behind every figure (key, title, kind, points, status, hours, dates). Intended to be exported once per grading period and attached to the lead's own records. Slate stores no grade and no judgment.

### 10.7 Fairness rules (enforced by UI, not by trust)

1. **Rubric first.** `rubric` is shown to each member on joining the project and linked from My Performance. Joining shows a short, non-blocking notice of **what is tracked and who can see it**. If `require_acknowledgement` is on, joining also requires a click (`acknowledged_at`). Slate does not assume Jira/ClickUp-style openness: the lead decides how much to share, but the notice itself is always shown (see 10.14).
2. **All work is a ticket.** Documentation, coordination, standup notes and coursework deliverables become items with a size, or the lead states in the rubric that they do not count. Slate has no setting for this on purpose: it is a scoping decision made when the ticket is created.
3. **Equal opportunity is visible.** The lead's member summary shows, per person, how many sized, ready tickets they were assigned and how long items waited on someone else (items `blocked` with a reason that names a person), so a low number can be traced to access, not effort.
4. **Numbers are one input.** The report has a free-text "context" field per period for the lead and one for the person, so an explanation sits next to the figure it explains.
5. **Notice, not secrecy.** The join notice (text editable by the lead) states what is tracked and who can see it, **including the lead's access to the Members panel and that each member can see their own summary**. Slate collects nothing that is not listed there.
6. **Rank is not a grade.** Standings are an input for the lead's attention and one-on-ones. The report in 10.6 never includes rank, only the person's own figures and tickets, so a grade is justified by evidence the student can check.

### 10.8 AI (optional, factual only)

Behind `PERFORMANCE_SUMMARY=auto`, an LLM may turn the computed table into a few plain sentences for the lead ("3 items idle 3+ days; 1 blocked since Tuesday; 6 of 8 hours target logged"). It may **not** score, grade, rank, rate effort, or comment on reliability or character. The deterministic table is always shown beside it.

### 10.9 Data model additions

```
checkins         id, project_id, user_id, kind (post|meeting), date, source (app|slack|api), day_hours numeric null, attended bool, note, created_at
checkin_items    checkin_id, item_id, progress_note, hours numeric null, blocked bool, need_help bool
project_members  + acknowledged_at, role_in_project (lead|member)      (the check-in roster, 10.2; extends §6)
performance_notes id, project_id, user_id, period_start, period_end, author_id, body, created_at   (lead or subject context)
```

Hours on an item are the sum of `checkin_items.hours`; there is no per-item column to edit directly. Indexes: `checkins(project_id, user_id, date)`, `checkin_items(item_id)`.

Activity rows added: `checkin_filed`, `over_budget`.

### 10.10 API additions

```
GET    /projects/:p/checkins?user=&from=&to=
POST   /projects/:p/checkins            {kind, date, day_hours?, items:[{key, progress_note, hours?, blocked?, need_help?}]}
POST   /projects/:p/checkins/meeting    {date, present_user_ids[]}                (lead)
GET    /projects/:p/performance/me?from=&to=
GET    /projects/:p/performance/team?from=&to=                                   → aggregate, no names
GET    /projects/:p/performance/standings?from=&to=&sprint=&sort=               (lead; members too, reduced columns, when performance_visibility = team)
GET    /projects/:p/performance/:user?from=&to=                                  (lead)
GET    /projects/:p/performance/:user/report?format=md|csv|pdf
POST   /projects/:p/performance/:user/notes   {period_start, period_end, body}
POST   /integrations/slack/command      (Slack signing-secret verified; /slate checkin)
```

### 10.11 Data handling

- If the project is used for course credit, the summary and report are likely **education records**. Confirm with the course instructor how they should be stored, shared and retained before using them for grades.
- Individual data appears in `/me/export` and is removed with `DELETE /me`, except the lead's own exported reports, which are outside Slate.
- On project archive, check-ins are retained read-only for the lead and the subject, and deletable by the subject on request.

### 10.12 Still not built (even with this section on)

A ranked view visible to members unless the lead set `performance_visibility = team` · one member's hours, attendance or over-budget figures visible to other members · rank in exported reports · composite scores · letter grades · timers or stopwatches · screenshots or activity monitoring · hours entered outside a check-in · AI scoring · per-person visibility of other members' individual summaries.

### 10.13 Build: Phase 8 — Check-ins & performance

Backend: `checkins` (CRUD, attendance derivation, blocker flag propagation), `performance` (summary queries from `items`, `activity`, `checkins`; team aggregate with the minimum-size rule; report export), signal job added to the existing digest ticker, Slack slash-command handler with signing-secret verification, `points_scale = hours`.
Frontend: project settings → Check-ins; Check-in sheet; Me page; lead-only Team and Members panels on the Overview, and the member detail page; Team summary tiles; join notice (with optional acknowledgement); visibility setting; report export button.
Tests: unit tests for signal thresholds, attendance slot derivation, the "fewer than 3 members" rule, and permission checks (a member requesting `/performance/:other` gets `forbidden`).

**Acceptance:**
1. Create a project with `hours` scale, `weekdays [tue, thu]`, target 8, hours `required`; add a rubric.
2. Add two members; each sees the join notice (and must click through it only if `require_acknowledgement` is on).
3. Create an 8-hour and a 4-hour ticket for one member; she files a check-in via Slack with 5.5 hours on the 4-hour ticket → she gets the over-budget nudge; at 6.5 hours the lead sees "well over budget."
4. Flag `blocked` with a note in a check-in → the item shows blocked on the lead's My Work.
5. Skip a Thursday check-in → the Me page counts the missed slot; no alert goes to the lead.
6. As a member (with `performance_visibility = lead_only`), `GET /performance/<other>` and `GET /performance/standings` return `forbidden` and the Members panel is absent from their Overview; as lead, the Overview opens with the Team and Members panels, and the Members panel ranks members by delivered points, shares a rank when the gap is under one ticket, and shows each row's context columns; `/performance/team` returns aggregates only, and returns nothing identifying when the team has fewer than 3 members.
7. As lead, open the Members panel and a member's detail page → nothing is recorded in `activity` and no view list exists in the API.
8. Export the weekly report as Markdown and CSV; every figure lists its items.
9. Set `performance_visibility = team` → a member sees the ranking with rank, name, delivered points and commitment rate (`completed / committed` with %) only (no hours, attendance, or over-budget), can view it for a closed sprint, and still gets `forbidden` on another member's detail page; a guest gets `forbidden` on the ranking; the member's Me page shows their own position (for example, "3rd of 6").

### 10.14 Open decisions for Bert

- The join notice is kept (non-blocking, text editable) even though Slate does not assume transparency. Some jurisdictions require employers to tell staff about electronic monitoring of work (for example the EU, and a few US states such as New York, Connecticut and Delaware). Confirm what applies to your users and adjust the default text.
- Do non-delivery tickets (docs, standup notes) count toward the grade? Decide in the rubric and size them accordingly.
- Confirm with the course instructor how records are stored and shared before using reports for grades.
- Threshold values in 10.4 (1.25×, 1.5×, 3 days) are starting points; adjust after one sprint of real data.
- Can a Slack app be installed in the workspace the students and developers use? It is required for DM prompts (10.16) and the `/slate checkin` command.
- Where should the agent's standup prompt live (suggested: `docs/agents/standup.md` in the repo, so it is versioned with the spec)?
- Should the summary also be sent to the lead as a Slack DM (needs a bot token), or only shown in Slate?

### 10.15 Agent & connector ingestion (Phase 8b)

#### 10.15.1 Purpose

A scheduled agent (Claude) reads the standup posts the day after they are due, files them in Slate, and writes a factual summary report. Slate exposes one door for this so that any client (Claude, a script, Zapier, another AI tool) can use it. Slate does not depend on any one of them.

#### 10.15.2 Principle: report, don't decide

Check-ins feed grades and rankings, so an agent records what people said and never changes outcomes. This is enforced by a token scope, not by trust.

| The agent may | The agent may only propose (in the report, for the lead to apply) | The agent may never |
|---|---|---|
| File check-ins (notes, hours, blocked, need help) with the Slack link | Status moves (e.g. "BAG-12 sounds ready for review") | Change points, assignee, `done`, or verification |
| Add a comment to a ticket with the Slack link | Re-sizing a ticket | Create, delete or reassign items |
| Set the `blocked` flag with a reason when a post says stuck or need help | | Manage members, settings or tokens |
| Create a standup summary report | | Mark attendance as absent (Slate derives missed slots, see 10.15.5) |

New token scope **`agent`** (alongside `read` and `read_write`, §3.11): read everything the token's user can read, plus `checkins/import`, comments, the blocked flag, and `reports`. Every other write returns `forbidden`. The activity log shows "Claude via token 'standup-agent'."

#### 10.15.3 Import endpoint

```
POST /projects/:p/checkins/import?dry_run=true|false
{
  "entries": [
    {
      "user_email": "student@school.edu",
      "date": "2026-10-20",
      "kind": "post",
      "source": "slack_import",
      "source_ref": "https://workspace.slack.com/archives/C123/p1760000000000100",
      "day_hours": 4,
      "raw_text": "BAG-12 login redirect: fixed, 3h. BAG-15 blocked on API keys, 1h",
      "items": [
        {"key": "BAG-12", "progress_note": "fixed", "hours": 3},
        {"key": "BAG-15", "progress_note": "waiting on API keys", "hours": 1, "blocked": true, "need_help": true}
      ]
    }
  ]
}
→ {"created": 1, "updated": 0, "unmatched": [{"source_ref": "...", "reason": "unknown_item BAG-99"}]}
```

Rules:
- Requires a `read_write` or `agent` token; at most 200 entries per call.
- **Idempotent** on `(project_id, source_ref)`: a rerun updates the same row and never duplicates.
- Users are matched by email. An unknown user or unknown item key puts the entry (or that line) in `unmatched`; nothing is guessed.
- If a post gives no number, `hours` is `null`. The agent never estimates hours.
- `blocked` and `need_help` propagate to the item exactly as for a normal check-in (10.3).
- `dry_run=true` returns the same response and writes nothing.

#### 10.15.4 Data model additions

```
checkins   + source_ref text null (unique per project), extracted bool, raw_text text null, edited_at null, edited_by null
comments   + source (app|slack_import|api), source_ref text null
reports    id, project_id, kind (standup_summary), period_start, period_end, body (markdown), created_by, created_by_token_id null, created_at
```

`checkins.source` gains the value `slack_import`. Reports are readable only by the project lead and workspace owner/admin.

#### 10.15.5 Missed check-ins

A slot is **missed** when nothing has been filed for it 24 hours after it was due, in the workspace timezone (add `workspaces.timezone` if the digest does not already have one). Slate derives this from `cadence`; the agent never writes an "absent" record. That gives the "check the day after" rule without the agent making attendance judgments.

#### 10.15.6 Standup summary report

Created by the agent after each import run, facts only (per 10.8):

- Per expected slot: who posted, who did not.
- Hours reported per person vs `weekly_hours_target`.
- Blockers and need-help requests, with ticket links.
- Tickets mentioned, with budget vs reported hours (e.g. "6 h reported on BAG-12, budget 4").
- Unmatched posts and ticket keys.
- A separate block, **Proposed changes (for the lead to apply)**, listing suggested status moves.
- A count of extracted entries, so the reader knows how much came from automated parsing.

It contains no ranking, no adjectives, and no comment on effort or reliability. It is shown in the lead-only part of the Overview as "Latest standup summary" with a history list. It is never posted to the team channel.

```
POST /projects/:p/reports      {kind, period_start, period_end, body}      (agent, read_write, lead)
GET  /projects/:p/reports?kind=                                           (lead only)
GET  /reports/:id                                                         (lead only)
```

#### 10.15.7 MCP server (`slate-mcp`)

A small server in the same Go module (`backend/cmd/mcp`), speaking MCP over stdio and streamable HTTP, authenticating with a Slate personal token. It wraps the API so Claude and other AI tools can use Slate as a connector, which also avoids restrictions on a cloud agent calling arbitrary hosts.

Tools:
`slate_list_projects` · `slate_get_sprint` · `slate_list_items` · `slate_get_item` · `slate_add_comment` · `slate_flag_blocked` · `slate_import_checkins` · `slate_create_report`

Tools for changing points, status, assignee, verification, members or settings are **not** exposed, and the server enforces the token scope as well.

#### 10.15.8 The scheduled run (Claude side)

Runs once a day at a fixed local time, for each project with check-ins on:

1. Read new posts in the standup channel since the last run (Slack connector, read-only).
2. Match each post to a Slate user (Slack email) and to ticket keys.
3. Call `slate_import_checkins` with `dry_run`, review `unmatched`.
4. Import for real.
5. Create the standup summary report with `slate_create_report`.

The prompt that does this is kept with the project docs (see 10.14), not hidden in a scheduler.

#### 10.15.9 Accuracy and recourse

- Imported check-ins are shown as **from Slack post**, with a link to the original message, so anyone can verify them.
- The member can edit their own imported check-in. The original `raw_text` is preserved, and the lead sees an "edited" mark.
- Hours extracted from free text are the weakest data in the system. The report states how many entries were extracted, and weekly figures show a count of extracted vs typed entries.
- Posts that follow the Slack slash-command format (10.3) are structured and need no extraction. The agent is the fallback for free-text posts.

#### 10.15.10 Build: Phase 8b — Agent & connector ingestion

Backend: `agent` token scope and enforcement in the auth middleware, `POST /checkins/import` with dry run, idempotency and unmatched reporting, `reports` feature, missed-slot derivation, `workspaces.timezone`.
MCP: `backend/cmd/mcp` with the eight tools, stdio and HTTP.
Frontend: "Latest standup summary" panel and report history on the lead Overview; "from Slack post" badge, link, and edit on imported check-ins; token creation with scope `agent`.
Tests: unit tests for import idempotency, unmatched handling, null hours, scope enforcement (an `agent` token calling `PATCH /items/:key` gets `forbidden`), missed-slot derivation with timezone and the 24-hour grace.

**Acceptance:**
1. Create a token `standup-agent` with scope `agent`. It can import check-ins, but `PATCH /items/BAG-12 {status: "done"}` returns `forbidden`.
2. Dry-run an import of two entries, one naming an unknown ticket → one `created`, one `unmatched`. Run it for real, then run it again → no duplicates.
3. An entry marked blocked sets the item's `blocked` flag with the reason and adds a comment with the Slack link.
4. A member has no post for Tuesday; on Wednesday, after the grace period, the Me page counts the slot as missed. No "absent" record was written by the agent.
5. The summary report appears on the lead's Overview; a member requesting `/reports/:id` gets `forbidden`.
6. A member edits an imported check-in; the lead sees the "edited" mark and the original `raw_text` is preserved.
7. The activity log shows "Claude via token 'standup-agent'."
8. From Claude, list the MCP tools; calling any change-points or change-status tool is not possible, and a direct call to the API with the same token fails.

### 10.16 Prompts & follow-ups (Phase 8c)

#### 10.16.1 Purpose

Slate can ask people for their standup update and follow up on thin or missing answers, mainly about status and blockers. The default channel is a **Slack DM**. Optionally, the substance of the reply can also be added as a comment on the ticket.

Prompts are off by default. Setting: `PROMPTS=off|deterministic|auto` (env, default `off`) plus `projects.settings.checkins.prompts` (bool, default false). `deterministic` sends only the template prompts that need no LLM; `auto` also lets a small model decide on follow-ups and parse replies.

#### 10.16.2 Prompt kinds

| Kind | Trigger | LLM? | May be mirrored to the ticket |
|---|---|---|---|
| `open_items` | A fixed time before an expected check-in is due (constant: 2 hours): lists the person's `doing` and `review` items | No | No |
| `thin_update` | An item in `doing` with no activity and no substantive note for 3 days, or a note the model judges too vague ("working on it") | Small model decides; wording is a template | Yes (the reply) |
| `blocker_detail` | An item is flagged `blocked` with no reason, or a reason that does not say what or who is blocking | Small model decides; wording is a template | Yes (the reply) |
| `over_budget` | From 10.4 | No | No |
| `missed_checkin` | A slot is missed (10.15.5) | No | No |

Questions about the person's own reporting (`over_budget`, `missed_checkin`, hours) stay in the DM only, because they read as performance questions.

#### 10.16.3 Delivery and replies

- Sent as a DM by **Slate's Slack app** (bot token, `SLACK_BOT_TOKEN`), never through a person's own account and never as the lead.
- The sender is identified as an automated assistant working for the project lead.
- The Slack user is matched by email (`users.lookupByEmail`) and stored in `user_identities`. If there is no match, the prompt is delivered as an in-app notification instead.
- Replies arrive through the Slack Events API (`message.im`, signature-verified at `/integrations/slack/events`). Slate parses the reply into a check-in entry or a ticket note (small model, 10.16.7) and replies in-thread with what it recorded, so the person can correct it. The person can also edit it afterward in Slate (10.15.9).
- If a prompt is not answered, there is one reminder in the same thread and then nothing more for that slot.

#### 10.16.4 Optional ticket comment

`projects.settings.checkins.mirror_replies_to_ticket` (bool, default **false**). When on, the status or blocker text from a reply to a `thin_update` or `blocker_detail` prompt is added as a comment on the ticket, marked "via Slack reply". The **question** is never posted to the ticket, and `over_budget`, `missed_checkin` and hours are never mirrored. With the setting off, nothing is posted to tickets.

Comments are written only in Slate. Posting to an external tracker such as Jira is deferred (see 10.17).

#### 10.16.5 Limits (enforced by Slate, not by the agent)

- At most **2 follow-ups per person per day**, and at most **1 per ticket per day**. `open_items` counts separately, once per expected slot.
- Nothing outside the project's cadence days, and nothing outside 08:00–19:00 in the person's own timezone (`users.timezone`).
- A prompt blocked by a limit is not sent. It is recorded with `suppressed_reason` (`daily_limit`, `ticket_limit`, `quiet_hours`, `off_cadence`, `no_slack_user`) so you can see that it was held back.
- Follow-ups stop as soon as the person answers.

#### 10.16.6 Wording

Messages come from fixed templates. The model only chooses whether to send and which ticket; it fills in facts (key, number of days, the person's last note) and writes nothing else. Tone is neutral and specific, tied to facts, never evaluative:

- `open_items`: "You have 3 items in progress: BAG-12, BAG-15, BAG-18. Reply with progress, anything blocking you, and hours."
- `thin_update`: "BAG-12 has had no update for 3 days. What is the next step, and is anything in the way?"
- `blocker_detail`: "BAG-15 is marked blocked. What are you waiting on, and from whom?"

Every message ends with a line saying it is automated, that the reply is recorded in Slate, and who the project lead is.

#### 10.16.7 Models and accuracy

| Task | Model |
|---|---|
| `open_items`, `over_budget`, `missed_checkin`, reminders | none |
| Extract hours, ticket keys, blockers from free text; parse replies | small, cheap model, constrained JSON output |
| Decide whether an update is too thin | small model |
| Weekly or periodic summary (10.15.6), and entries the small model marks low-confidence | larger model, run rarely |

Config: `LLM_PROVIDER`, `LLM_MODEL_FAST`, `LLM_MODEL_SUMMARY`. Slate calls the provider itself, so nothing depends on a Claude session being active.

- **Validate every output.** Ticket keys must exist in the project, hours must be numbers, and anything that fails goes to `unmatched`. A missing number stays `null` and is never estimated.
- **Evaluate before turning on `auto`.** `make eval-standup` runs the extractor over a hand-labelled fixture of real posts (`docs/fixtures/standup-posts.jsonl`) and prints accuracy for hours, keys and blockers. Low-confidence results go to the larger model or to `unmatched`.
- **Privacy.** Posts and replies are sent to the LLM provider. The join notice says so. Check the provider's retention terms before using the data for graded work.

#### 10.16.8 Data model additions

```
prompts          id, project_id, user_id, item_id null, kind, channel (slack_dm|in_app), text, model null, sent_at null, slack_ref null,
                 replied_at null, reply_text null, reply_checkin_id null, mirrored_comment_id null, suppressed_reason null, created_at
user_identities  user_id, provider (slack; others later), external_id, confirmed_at         PK(user_id, provider)
checkins         + source value slack_reply
```

`user_identities` is a general table so that other providers can be added later without a migration.

#### 10.16.9 API additions

```
POST /projects/:p/prompts        {user_id, item_key?, kind}      (lead, agent) → 201 {id} | 200 {suppressed_reason}
GET  /projects/:p/prompts?user=                                   (lead: anyone's; a member: their own)
POST /integrations/slack/events                                   (Slack signature verified)
```

Token scope `agent` (10.15.2) gains permission to create prompts. A prompt is always checked against 10.16.5 before sending.

A person sees every prompt sent to them and every reply on their Me page. The lead sees all of them.

#### 10.16.10 Join notice

The default join notice (10.7) gains two lines: that Slate may send automated Slack DMs asking for updates, and that replies may be processed by an LLM provider.

#### 10.16.11 Build: Phase 8c — Prompts & follow-ups

Backend: `prompts` feature (templates, limits, suppression, send, reminder), Slack app client (DM send, `lookupByEmail`, Events handler with signature verification), reply parsing with output validation, `user_identities`, optional ticket comment, `PROMPTS` modes, LLM client with two model slots, `make eval-standup`.
Frontend: project setting for prompts and mirroring, prompt history on the Me page and the lead's member detail page, "unmatched Slack user" warning in People.
Tests: unit tests for each limit and suppression reason, template rendering, reply parsing validation (unknown key, missing hours stays `null`), mirroring on and off, signature verification.

**Acceptance:**
1. With `PROMPTS=deterministic`, a member gets a DM listing their open items before the Tuesday slot; a guest gets nothing.
2. The member replies in free text → a check-in with source `slack_reply` appears, marked extracted, with `hours = null` when no number was given, and Slate confirms in-thread what it recorded.
3. Trigger three follow-ups for one member in a day → the third is not sent and is recorded with `suppressed_reason = daily_limit`.
4. A prompt due outside 08:00–19:00 or on a non-cadence day is recorded with `quiet_hours` or `off_cadence`.
5. An item in `doing` with no update for 3 days → one `thin_update` DM from the template; replying with a blocker sets the item's `blocked` flag and reason.
6. With `mirror_replies_to_ticket` on, the reply's blocker text appears as a ticket comment "via Slack reply" and the question does not; with it off, nothing is posted to the ticket.
7. A member sees their own prompt history; requesting another member's returns `forbidden`.
8. `make eval-standup` prints accuracy for hours, keys and blockers.
9. A member with no matching Slack account receives the prompt as an in-app notification, and the lead sees the "unmatched Slack user" warning.

### 10.17 Deferred to a later version

Not built now, and nothing in this section depends on them:

- **Extending the Jira CSV import and export** (§11.1). The first build already contains them; they stay as they are.
- **Live Jira sync or "Jira mode"** (§11.2): a project whose source of truth is Jira, Atlassian OAuth, status-category mapping, posting comments to Jira issues, matching people by Atlassian account ID.
- **Anything on the Atlassian Marketplace.**

What stays in the schema so these can be added later without a migration: the nullable `jira_key` and `source` columns on items (already in §6), and the `user_identities` table (10.16.8). Nothing else Jira-related is added for now (for example, no `external_status` column and no status-category map).

What is **not** deferred: Markdown export (`PROJECT.md`) and JSON export of a project, which are small, need no Jira knowledge, and back the "open doors" principle and `DELETE /me` (export, then delete). Personal API tokens and the `slate-mcp` connector (10.15) also stay.

## 11. Later versions (designed, not built)

Nothing new in this section is to be built now, not even as stubs. The Jira CSV import/export in §11.1 already exists from the first build and is frozen (not extended). The rest is kept so the design is not lost and so the schema (`jira_key`, `source`, `user_identities`) leaves room for it.

### 11.1 Jira CSV import / export
**Status:** built in the first build (9 Oct 2026) and frozen. The description below is the design it follows.

**Import (CSV, the format Jira's "Export → CSV (all fields)" produces):**
Mapping table (editable in the import screen, defaults shown):

| Jira column | Slate |
|---|---|
| Issue key | `jira_key`; number preserved in title prefix only if the user ticks "keep keys" |
| Summary | title |
| Description | description (Jira wiki markup → markdown best-effort: headings, bold, lists, code blocks, links) |
| Issue Type | Bug→bug, Story/Task/Sub-task→task, Epic→goal, New Feature/Improvement→feature, else task |
| Status | To Do/Open/Backlog→backlog or todo (user chooses), In Progress→doing, In Review/Code Review→review, Done/Closed/Resolved→done |
| Priority | Highest/Blocker→urgent, High→high, Medium→medium, Low/Lowest→low |
| Assignee / Reporter | matched by email, else by display name, else left empty and listed in the import report |
| Sprint | creates sprints by name (dates unknown → planned, user fills dates) |
| Story Points / Story point estimate | points |
| Parent / Epic Link | parent_id (resolved after all rows are created) |
| Labels | labels |
| Components | section (first component) |
| Created / Resolved | created_at / done_at |
| Comments (Jira exports as repeated "Comment" columns) | comments with original author name in the body if no matching user |

Import is a dry-run first: parse → show counts, unmatched users, unmatched statuses → confirm → create. An `import_jobs` row records the file, mapping, counts and errors. Re-importing the same `jira_key` updates rather than duplicates.

**Export:** CSV in the column layout Jira's CSV importer expects (Summary, Issue Type, Status, Priority, Assignee, Reporter, Sprint, Story Points, Parent, Labels, Description, Created, Issue Id, Parent Id), also available per filter from the List view. (The JSON and Markdown exports already exist in v1, §3.11.)

Endpoints and table when built: `POST /projects/:p/imports/jira` (multipart CSV + mapping JSON, `?dry_run=true`), `GET /imports/:id`, `GET /projects/:p/export.csv`, `import_jobs (id, workspace_id, project_id, user_id, source, file_name, mapping jsonb, dry_run, counts jsonb, errors jsonb, created_at)`, feature folders `imports` (backend and frontend wizard), a Jira wiki-markup → markdown converter with tests, and a `docs/fixtures/jira-sample.csv` of about 20 realistic rows.

### 11.2 Jira mode (live sync)
A per-project backend mode: `native` (Slate is the source of truth, the default) or `jira` (Jira is, and Slate's database is a synced cache). Slate becomes a faster, simpler front end to Jira.

- **Writes go to Jira first**, then update the cache. Webhooks plus a periodic poll keep the cache fresh. Jira Cloud's REST API and Agile API cover issues, comments, transitions, assignees, labels and sprints.
- **Status:** Jira workflows are custom per project, but each Jira status belongs to one of three categories (To Do, In Progress, Done). Map by category, and let the user pin exceptions (e.g. "In Review" → `review`). Status changes are Jira *transitions*; if Jira refuses one (required fields, blocked move), Slate shows Jira's error and does not change its cache.
- **Story points** live in a custom field whose id differs per Jira instance; discover it at connect time. Other custom fields are shown read-only with an "Open in Jira" link, not modeled.
- **Lossy by design:** Slate-only concepts (the seven kinds, `blocked` and `needs_verification` flags, votes, the Inbox, check-ins) have no Jira equivalent. Jira-backed projects sync the core fields only: title, description, status, assignee, priority, points, sprint, labels, comments and parent.
- **People:** matched by Atlassian account ID (Jira may hide emails), confirmed once by each user and stored in `user_identities` with provider `atlassian`.
- **Auth and limits:** OAuth 2.0 (3LO); Atlassian rate-limits API calls, so keep a local cache.
- **Prompts:** with Jira mode, the optional ticket comment of §10.16.4 could be posted to the Jira issue as the integration user, which notifies watchers. Use sparingly.
- **Distribution:** a listing on the Atlassian Marketplace is the likely channel for this mode. Check Atlassian's current API terms and marketplace rules before committing.
