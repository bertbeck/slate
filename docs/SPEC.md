# SLATE · Product Specification (v1)

> Working name **Slate** — a clean slate. Rename freely; the Go module is `slate`, the Flutter project is `slate`.

A project manager that is simpler than Jira, ClickUp and TaskPanzer and still does the things a small software team actually needs: sprints of any length, points, tasks, bugs, features, goals, suggestions, issues, deficiencies, project overviews, invitations, dashboards, and a round-trip with Jira.

Written 9 Oct 2026 from a tour of Bert's TaskPanzer workspace (`bettyboulder.taskpanzer.com`), ClickUp and Jira experience, and the conventions used in `~/projects/confidence` and `~/projects/world_problems`.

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
5. **Zero configuration to start.** Create a workspace, name a project, add an item. Every project ships with the same statuses, priorities and dashboards. Settings exist only for things that differ between teams (point scale, sprint length default, verification on/off).
6. **Keyboard and quick-add first.** `C` creates, `/` searches, `⌘K` runs any command. Quick-add parses `Fix login redirect #bug !high @rudra 3pts ~sprint`.
7. **Honest numbers.** Progress is points done ÷ points planned when points exist, else items done ÷ items. No "productivity scores", no leaderboards, no confetti.
8. **Open doors.** Markdown export of any project, Jira CSV round-trip, a REST API with personal tokens so AI tools (Claude, Codex, Cursor) can read and update items.

## 3. Concepts

### 3.1 Workspace
The account boundary (e.g. "Betty"). Has members, projects, and settings. A user may belong to several workspaces; the app remembers the last one.

### 3.2 Users, roles, invitations
- **No passwords.** Magic link by email + Google sign-in (same as Confidence/Solvable).
- Workspace roles: `owner` (billing, delete workspace), `admin` (manage members, projects, settings), `member` (create/edit items, run sprints), `guest` (read + comment + submit suggestions/issues on projects they are invited to).
- **Invitation flow:** admin enters email(s) + role → invitation row with token, 7-day expiry → email with link → recipient signs in with that email (magic link or Google) → membership created, invitation marked accepted. Pending invitations are listed and can be resent or revoked. A guest invitation can be scoped to specific projects.
- Project membership is implicit for members and admins (all projects) unless a project is marked **private**, in which case it has an explicit member list. Guests are always explicit.

### 3.3 Project
`name, key (3–6 upper letters, e.g. BAG), description (markdown), color, status (active · paused · done · archived), lead, sections[] (free strings e.g. Frontend, Backend, API), settings { points_scale: fibonacci|linear|none, default_sprint_days: 14, verification_required: bool }`.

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
| `points` | nullable int. Scale enforced by project setting (fibonacci 1 2 3 5 8 13 21, linear 1–10, or none). |
| `assignee_id`, `reporter_id` | One assignee. "Pairing" is a sub-item each. |
| `sprint_id` | nullable. |
| `parent_id` | one level only; a goal's children are the items that count toward it. |
| `section` | string from the project's sections list (TaskPanzer's "Section"). |
| `labels[]` | free-form, workspace-scoped, colored. |
| `due_date`, `start_date` | nullable. |
| `links[]` | `{url, label}` — TaskPanzer's "affected links", generalised. |
| `severity` | bugs/deficiencies only: `s1 · s2 · s3 · s4`. |
| `votes` | suggestions/issues only: count + voter list. |
| `source` | `app · form · jira · api` — where it came from. |
| `jira_key` | preserved on import for round-trip. |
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

### 3.7 Views (all the same data)
| View | What it is |
|---|---|
| **My Work** (home) | Tiles: Overdue · Due today · Blocked · Waiting on me (review/verification) · Mentions · Active sprint health. Lists: Next up (assigned, by priority then due), Inbox items I should triage (admins/leads). TaskPanzer's *My Focus* done right. |
| **Project → Overview** | Progress bar, active sprint card with burndown, goals with progress, open bugs by severity, debt register, recent activity, members. This is the "project overview" the user asked for. |
| **Project → Board** | Kanban by status. Swimlanes optional by assignee or kind. Drag to change status/position. Filter chips: kind, assignee, label, sprint, priority, section. |
| **Project → List** | Dense table, sortable, same filters, inline edit of status/assignee/points/priority/due. Bulk select → move to sprint, set label, set assignee. |
| **Project → Sprints** | Active sprint board (board filtered to sprint) + Planning + Closed sprints with velocity chart. |
| **Project → Goals** | Goals as cards with progress, target date, children. |
| **Project → Inbox** | Suggestions and issues awaiting triage, sorted by votes then age. One-click accept/later/decline. |
| **Workspace → Dashboard** | Cross-project: overdue, blocked, sprint health per project, workload (open points per person, "overloaded" > 1.5× median), activity trend (items touched per day, last 30), stale items (no activity 7+ days). |
| **Workspace → People** | Members, roles, pending invitations, each person's open items and points. |
| **Calendar** | Items by due date, sprints as bands. Month only. |
| **Search** | `/` anywhere: items across projects, by key, title, text. |

No Gantt, no time tracking, no docs/wiki, no whiteboards, no chat in v1 (ClickUp has them all; that is the point).

### 3.8 Intake form (public)
Each project can enable a public URL `/intake/<token>` showing a two-field form (title, description, optional email, optional screenshot) that creates a `suggestion` or `issue` with `source = form`. Rate-limited by IP. This replaces TaskPanzer's Forms module with one purpose-built page.

### 3.9 Notifications
In-app only in v1 (bell with unread count): assigned to you, mentioned, your item commented, item you watch changed status, verification requested, invitation accepted. Daily email digest (opt-in, 8:00 workspace time): what's due today, overdue, blocked, and yesterday's changes — the *Daily Brief* with no AI needed. Slack webhook per workspace (optional) receives the same digest — this feeds Bert's standup automation.

### 3.10 Jira import / export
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

**Export:** CSV in the column layout Jira's CSV importer expects (Summary, Issue Type, Status, Priority, Assignee, Reporter, Sprint, Story Points, Parent, Labels, Description, Created, Issue Id, Parent Id) plus a JSON export of the whole project (items, sprints, comments, attachments as URLs). Both also available per filter from the List view.

**Live Jira sync** (API token, pull/push) is deferred to v2; the schema keeps `jira_key` and `source` so it can be added without migration.

### 3.11 Markdown & API for AI tools
- **Export project as Markdown** — `PROJECT.md` with overview, goals, active sprint, and every open item grouped by status; exactly the file Bert likes to hand to an AI tool or a developer.
- **Personal API tokens** (Settings → API) — scoped to a workspace, `read` or `read_write`. Every endpoint in §5 works with `Authorization: Bearer slate_…`. The token's name appears in the activity log ("Claude via token 'cowork'"). This is how an AI agent can create a task, move it, or read the sprint.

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

Deliberately **not** built: time tracking, Gantt, docs, chat, whiteboards, custom statuses, custom fields, automations builder, recorded workflows, secret notes, clients, groups, multiple assignees, recurring tasks. Each is a v2 candidate only if a real user asks.

## 5. API (REST, `/api/v1`)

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
PATCH  /workspaces/:ws             {name, slack_webhook_url, digest_hour}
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
GET    /workspaces/:ws/tokens · POST {name, scope} → {token once} · DELETE /:id
GET    /workspaces/:ws/search?q=

POST   /workspaces/:ws/projects    {name, key, description, color, sections[], settings}
GET    /workspaces/:ws/projects
GET    /projects/:p                                              (p = id or key)
PATCH  /projects/:p
DELETE /projects/:p                                              (archive; hard delete only by owner with ?confirm=KEY)
GET    /projects/:p/overview                                     → progress, sprint, goals, bugs by severity, debt, activity, members
GET    /projects/:p/members · POST {user_id} · DELETE /:user     (private projects / guests)
GET    /projects/:p/export.md
GET    /projects/:p/export.json
GET    /projects/:p/export.csv                                   (Jira layout; accepts item filters)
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
POST   /sprints/:id/start
POST   /sprints/:id/close          {carry: next|backlog, per_item?: {key: next|backlog}}
GET    /projects/:p/velocity                                     → last N closed sprints {planned, completed}

GET    /me/notifications?unread=  · POST /me/notifications/read {ids[]|all}
GET    /projects/:p/activity?page=
POST   /projects/:p/imports/jira   multipart csv + mapping json, ?dry_run=true  → report
GET    /imports/:id
```

Rate limits: 60 req/min per token for public intake; 600 req/min per user otherwise. All list endpoints page at `size ≤ 200`.

## 6. Data model (Postgres, GORM, migrations in code)

```
users            id, email (unique, lower), name, avatar_url, timezone, created_at
devices          id, user_id, device_id (X-Device-Id), last_seen
magic_links      token_hash, email, expires_at, used_at
workspaces       id, name, slug, slack_webhook_url, digest_hour, created_at
memberships      workspace_id, user_id, role, created_at            PK(workspace_id,user_id)
invitations      id, workspace_id, email, role, project_ids jsonb, token_hash, expires_at, accepted_at, invited_by
api_tokens       id, workspace_id, user_id, name, scope, token_hash, last_used_at
projects         id, workspace_id, key (unique per ws), name, description, color, status, lead_id, sections jsonb, settings jsonb, intake_token, next_item_number, archived_at
project_members  project_id, user_id                               (private projects & guests)
labels           id, workspace_id, name, color
sprints          id, workspace_id, project_id null, number, name, goal, start_date, end_date, state, planned_points, completed_points, started_at, closed_at
items            id, project_id, number, key (generated BAG-42, unique), kind, title, description, status, blocked, blocked_reason, needs_verification, verified_by, verified_at, priority, points, severity, assignee_id, reporter_id, sprint_id, parent_id, section, due_date, start_date, links jsonb, source, jira_key, position, done_at, created_at, updated_at, last_activity_at
item_labels      item_id, label_id
votes            item_id, user_id
watchers         item_id, user_id
comments         id, item_id, author_id, body, created_at, edited_at
attachments      id, item_id, uploader_id, name, size, mime, path, created_at
activity         id, workspace_id, project_id, item_id, actor_id, actor_token_id null, action, field, old jsonb, new jsonb, created_at
notifications    id, user_id, kind, item_id, actor_id, read_at, created_at
import_jobs      id, workspace_id, project_id, user_id, source, file_name, mapping jsonb, dry_run, counts jsonb, errors jsonb, created_at
```

Indexes: `items(project_id, status)`, `items(assignee_id, status)`, `items(sprint_id)`, `items(last_activity_at)`, `activity(item_id, created_at)`, `activity(workspace_id, created_at)`, full-text `items(title, description)` via a generated tsvector column.

Burndown and velocity are computed on read from `activity` (status→done with points at that moment) and cached in memory for 60 s; no scheduled job except the daily digest (a goroutine ticker checked every minute against `digest_hour`).

## 7. Frontend (Flutter, web + iOS + Android)

### 7.1 Navigation
Left rail (collapsible, icons+labels): **My Work · Projects · Dashboard · People · Calendar**, then the current project's tabs when inside one: **Overview · Board · List · Sprints · Goals · Inbox**. Top bar: workspace switcher, search (`/`), bell, `+ New` (`C`), avatar. Mobile: bottom nav with My Work · Board · New · Search · More.

### 7.2 Screens (feature folders)
`auth` (sign-in, verify, invitation accept) · `workspace` (switcher, create, settings, people, invitations, tokens) · `my_work` · `dashboard` · `projects` (list, create — one screen, three fields) · `overview` · `board` · `list` · `items` (detail panel, create sheet, quick-add bar, comments, attachments, activity) · `sprints` (active, planning, close dialog, velocity) · `goals` · `inbox` · `calendar` · `search` · `notifications` · `imports` (Jira import wizard: upload → mapping → dry-run report → confirm) · `intake` (public page, no auth).

### 7.3 Item detail
Opens as a right-side panel on desktop (board/list stay visible) and a full page on mobile. Top: key, kind chip (click to change), title (inline edit). Left: description, sub-items, comments. Right: status, assignee, priority, points, sprint, section, labels, dates, links, flags, watchers. Bottom: activity. Every field saves on change (optimistic, with undo toast).

### 7.4 Design
Material 3, Inter (google_fonts), one accent color per workspace (default indigo), neutral greys, status colors fixed (backlog grey · todo blue · doing amber · review purple · done green), blocked = red left edge, kinds have icons not colors. Density: comfortable on desktop, no card taller than 72 px on the board. Light and dark themes. Empty states explain the one next action.

## 8. Non-functional
- Response time: list/board ≤ 300 ms at 10k items per project (indexes above, pagination, `select` only needed columns).
- Web build served by the Go binary under `/` with `/api/v1` beside it (one deploy, like betty).
- Attachments on disk at `ATTACHMENTS_DIR` by default; S3-compatible when `S3_BUCKET` is set.
- Backups: Postgres only; attachments directory is the only other state.
- Tests: backend unit tests for sprint rules, quick-add parser, Jira mapping, burndown math, role checks; one HTTP journey test (sign-in → workspace → project → items → sprint start → move → close → export). Flutter: cubit tests for board moves and quick-add parsing; widget test for the item panel.

## 9. Build phases (what Sonnet should ship, in order)
1. **Skeleton** — repo layout, Makefile, config, DB, auth, users, workspaces, memberships, invitations, Flutter shell with sign-in and workspace switcher.
2. **Items** — projects, items CRUD, labels, comments, attachments, activity, item panel, board, list, quick-add.
3. **Sprints** — sprint CRUD, start/close with carry-over, planning, burndown, velocity, sprint health; My Work.
4. **Kinds** — goals with progress, inbox with votes/triage, public intake, deficiencies on Overview, verification flow.
5. **Dashboards** — project Overview, workspace Dashboard, People, Calendar, notifications, daily digest (email + Slack).
6. **Doors** — Jira CSV import (dry-run → confirm) and export, JSON export, Markdown export, API tokens.
7. **Polish** — search, keyboard shortcuts, ⌘K palette, mobile layout, dark theme, empty states, analyzer clean, tests green.

Each phase ends with the acceptance walk-through in `BUILD-PROMPT.md`.
