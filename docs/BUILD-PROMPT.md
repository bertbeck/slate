# BUILD PROMPT — paste this to Claude Sonnet 5.5 (Cowork, with `~/projects/project-manager` attached)

You are building **Slate**, a simple project manager (Flutter front end + Go back end). The repo is `~/projects/project-manager` and is currently empty except for `docs/`. Read these three files completely before writing any code, in this order:

1. `docs/CONVENTIONS.md` — the repo layout, Go/Flutter patterns, envelopes, auth, ports. Follow it exactly; do not introduce another architecture, state library, or folder scheme.
2. `docs/SPEC.md` — the product: concepts, kinds, sprints, views, API, data model, innovations, and the list of things deliberately not built.
3. This file — how to work, the order of phases, and the acceptance walk-through.

If `~/projects/confidence` is attached, use `backend/internal/common/*.go`, `backend/internal/middleware/*.go`, `backend/internal/features/auth/*`, `frontend/lib/core/network/api_client.dart` and `frontend/lib/app/router/*` from it as the reference implementation — copy the patterns (and the files where they are generic), rename module `confidence` → `slate`, ports 8020/3020 → 8030/3030, database `confidence` → `slate`.

## How to work

- Build **in phases** (below). Finish a phase — compiling, vetted, analyzer-clean, acceptance steps passing — before starting the next. Do not scaffold all features at once.
- Keep the mandate: **simple and very useful.** When the spec is silent, choose the option with fewer concepts and fewer settings. Never add a configuration screen to avoid a product decision.
- Do not build anything listed under "Deliberately not built" in `SPEC.md` §4, even as stubs.
- Back end first within each phase (so the API is real), then the Flutter screens against it, then tests.
- After each phase: update `docs/HANDOFF.md` (status · run · built · not built · next) and `docs/API.md` (endpoints with one example each), and run `make test` and `make analyze`.
- Commit at the end of every phase on branch `main` with message `phase N: <summary>`.
- Keep files small: a handler, service or cubit over ~300 lines should be split by sub-feature.
- Ask Bert only when a choice is irreversible and the spec does not decide it. Otherwise decide, note the decision in `HANDOFF.md` under "Decisions", and continue.

## Phases

### Phase 1 — Skeleton & people
Backend: `cmd/server`, `config`, `database` (connect + automigrate + seed), `common`, `middleware`, features `auth` (magic link + Google, JWT, `X-Device-Id`), `users` (`/me`, export, delete), `workspaces`, `invitations` (create, list, resend, revoke, accept; email via the same mail provider as magic links; 7-day expiry; project-scoped guests), `tokens` (personal API tokens, hashed at rest, `Bearer slate_…` accepted by the auth middleware with the token's user and scope). Makefile, `.env.example`, `README.md` (run instructions).
Frontend: app shell, theme (light/dark), router with auth guard, `auth` (sign-in, verify, "Open the sign-in link" in dev), `workspace` (create, switcher, settings, People page with roles, invitations list with resend/revoke, API tokens page showing a token once).
Accept: sign in with a fresh email → create workspace "Betty" → invite a second email as member → sign in as it in another browser → accept invitation → both see People with the right roles; a `read_write` token created in settings can `GET /me` with curl.

### Phase 2 — Projects & items
Backend: `projects` (CRUD, key generation `BAG-42` with `next_item_number` under a row lock, sections, settings, archive), `labels`, `items` (CRUD, filters, `move`, `bulk`, `quick` with the quick-add grammar parser in `items/quick.go` + unit tests, sub-items, links, flags), `comments` (with @mention extraction), `attachments` (disk by default, 10 MB, jpg/png/pdf/docx), `activity` (every field change recorded in the service layer with old/new), `search` (tsvector).
Frontend: `projects` (list, create with three fields: name, key auto-suggested, color), `board` (five columns, drag-and-drop, blocked edge, verification shield, filter chips, swimlane toggle), `list` (dense table, inline edit, bulk bar), `items` (detail panel as a sub-route, create sheet, quick-add bar with live chips, comments, attachments with paste-to-upload, activity), `search` (`/`).
Accept: create project BAG → quick-add `Fix login redirect #bug !high @<me> 3pts` → it appears in Backlog as a bug, high, 3 points, assigned → drag to Doing → activity shows the status change → add a comment with an @mention → upload a screenshot → open `/w/betty/p/BAG/i/BAG-1` directly in a new tab and see the panel.

### Phase 3 — Sprints & My Work
Backend: `sprints` (CRUD, `start` refusing a second active sprint with `sprint_active`, `close` with carry-over to a new sprint of the same length or to backlog, planned/completed snapshots, velocity over last 3 closed, burndown computed from activity, health state), workspace-level sprints, `dashboard` → `GET /workspaces/:ws/my-work`.
Frontend: `sprints` (active board, planning two-pane with points total vs average velocity and amber over-commit shading, close dialog listing unfinished items with per-item choice, closed sprints with velocity bar chart), `my_work` (tiles + Next up + Inbox-to-triage).
Accept: create a 10-day sprint with a goal → plan 3 items (8 points) → start → move one to Done → burndown shows the drop and health says on track/behind correctly → close with carry-over → a new 10-day sprint exists holding the two unfinished items → velocity page shows 3 completed of 8 planned.

### Phase 4 — Kinds: goals, inbox, intake, debt, verification
Backend: goal progress (`items/goals.go`), `triage`, `vote`, `intake` (public token endpoint, IP rate limit, optional attachment), verification (`verify`, project default for bugs), Overview endpoint with bugs-by-severity and debt register.
Frontend: `goals` (cards with progress and children), `inbox` (votes, accept/later/decline), `intake` (public page without auth, also reachable on mobile), `overview` (progress, sprint card with burndown, goals, bugs, debt, activity, members), verification button on done items with the flag, kind chip switcher on the item panel.
Accept: enable intake on BAG → open the public link in a private window → submit a suggestion with a screenshot → it appears in Inbox with source "form" → a member votes → lead accepts as feature → it keeps its votes and comment history → create goal "Launch Madison" with two child tasks, finish one → goal shows 50% (or the points-weighted figure, and the UI says which) → mark a bug done with verification on → it appears under "Waiting on me" for another member → verify → verified_by recorded.

### Phase 5 — Dashboards, calendar, notifications, digest
Backend: `dashboard` workspace tiles (overdue, blocked, per-project sprint health, workload with overloaded rule, activity trend 30 days, stale items 7+ days), `notifications` (assigned, mentioned, commented, watched status change, verification requested, invitation accepted), `digest` (ticker, per-workspace `digest_hour`, email to opted-in members, Slack webhook if set; deterministic text, no LLM).
Frontend: `dashboard`, `calendar` (month, items by due date, sprint bands), `notifications` (bell, list, mark read), stale-item "Still relevant?" actions, digest opt-in on profile.
Accept: with two projects and one sprint each, the workspace dashboard shows both sprint healths; set `digest_hour` to the next minute (dev override `DIGEST_RUN_NOW=true` is acceptable) and see the digest in the mail log and posted to a test Slack webhook; mention a user → bell count increments for them.

### Phase 6 — Doors: Jira import/export, JSON, Markdown
Backend: `imports` (multipart CSV + mapping JSON, dry-run report, Jira wiki-markup → markdown converter in `imports/jirawiki.go` with tests, user matching by email then name, parent resolution after insert, sprints by name, upsert on `jira_key`, `import_jobs` record), `exports` (`export.csv` in Jira importer layout honoring item filters, `export.json`, `export.md`).
Frontend: `imports` wizard (upload → mapping table with defaults → dry-run report with unmatched users/statuses → confirm → result), export buttons on Overview and List.
Accept: export BAG to CSV → import it into a new project BAG2 as dry-run → counts match → confirm → items, sprints, comments, parents and labels are present; import a real Jira CSV (`docs/fixtures/jira-sample.csv`, which you create with ~20 realistic rows including Epics, Sub-tasks, two sprints and comments) and verify the mapping report; `export.md` opens as a readable `PROJECT.md`.

### Phase 7 — Polish
Keyboard shortcuts (`C` new, `/` search, `⌘K` palette with commands: new item, go to project, start/close sprint, switch workspace, toggle theme), mobile bottom nav and full-page item view, empty states with one action each, dark theme pass, performance check with a seeded 5 000-item project (`make seed-demo`), analyzer and tests green, `HANDOFF.md` final.
Accept: the full walk-through below passes on desktop web and on a phone via `make web-lan`.

## Full acceptance walk-through (run after Phase 7, ~20 minutes)
1. Sign in by magic link; create workspace; invite a member and a guest scoped to one project; both accept.
2. Create project with key; add six items by quick-add covering all seven kinds (goal via the form); label two; link one as a sub-item.
3. Plan and start a 7-day sprint over-committed vs. velocity (amber); move items across the board; block one with a reason; verify a done bug.
4. Submit a suggestion through the public intake page; vote; accept it as a feature; see it in the sprint planning backlog.
5. Open My Work: overdue, blocked, waiting-on-me and mentions are correct for each of the three users.
6. Close the sprint with carry-over; check velocity and the new sprint.
7. Overview shows progress, goals, bugs by severity, debt register, activity.
8. Export CSV, JSON and Markdown; import the CSV into a new project; run a dry-run on the Jira fixture.
9. Use a personal token with curl to create an item and move it; the activity log names the token.
10. Receive the daily digest by mail log and Slack.
11. Repeat 2–5 on a phone.

## Definition of done for the whole build
`make db && make api` and `make web` run from a clean clone with only `.env` copied; `make test` and `make analyze` are clean; `docs/HANDOFF.md` and `docs/API.md` are current; nothing from the "deliberately not built" list exists in the code.
