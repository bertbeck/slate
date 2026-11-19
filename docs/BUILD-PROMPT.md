# BUILD PROMPT — paste this to Claude Sonnet 5.5 (Cowork, with `~/projects/project-manager` attached)

You are building **Slate**, a simple project manager (Flutter front end + Go back end). The repo is `~/projects/project-manager`. **It already contains a first build of Phases 1–7 from 9 Oct 2026** (backend tested against Postgres; frontend written but never compiled). Read `docs/HANDOFF.md` first for exactly what exists, what is not built, and the decisions already taken. Then read these three files completely before writing any code, in this order:

1. `docs/CONVENTIONS.md` — the repo layout, Go/Flutter patterns, envelopes, auth, ports. Follow it exactly; do not introduce another architecture, state library, or folder scheme.
2. `docs/SPEC.md` — the product: concepts, kinds, sprints, views, API, data model, innovations, the opt-in check-ins and performance features (§10), and the list of things deliberately not built or deferred (§4, §10.12, §10.17, §11).
3. This file — how to work, the order of phases, and the acceptance walk-through.

If `~/projects/confidence` is attached, use `backend/internal/common/*.go`, `backend/internal/middleware/*.go`, `backend/internal/features/auth/*`, `frontend/lib/core/network/api_client.dart` and `frontend/lib/app/router/*` from it as the reference implementation — copy the patterns (and the files where they are generic), rename module `confidence` → `slate`, ports 8020/3020 → 8030/3030, database `confidence` → `slate`.

## How to work

- Build **in phases** (below). Finish a phase — compiling, vetted, analyzer-clean, acceptance steps passing — before starting the next. Do not scaffold all features at once.
- **Where the build stands:** Phases 1–7 exist from the first build (see `docs/HANDOFF.md`). First, on the Mac, get the frontend compiling (`make web-setup`, `flutter analyze`, fix what it reports) and walk through the acceptance walk-through for what exists. Then build Phases 8, 8b, 8c. The unfinished Phase 7 items (single-key shortcuts, dark-theme pass, phone pass, `make seed-demo`) can follow Phase 8. Phase numbers are stable references. Do not rebuild features that already exist; extend them.
- **Existing code wins over the spec's sketches.** The first build scoped routes under `/api/v1/workspaces/:ws/...`, made item detail a full page at `/w/:ws/i/:key`, and shows five board columns including Backlog (HANDOFF "Decisions"). Endpoints in SPEC §10 are written as `/projects/:p/...`; add them following the existing routing pattern, and keep `docs/API.md` as the source of truth for paths.
- Keep the mandate: **simple and very useful.** When the spec is silent, choose the option with fewer concepts and fewer settings. Never add a configuration screen to avoid a product decision.
- Do not build anything listed under "Deliberately not built" in `SPEC.md` §4 or §10.12, and nothing new from §11 (Jira mode or any extension of Jira import/export), even as stubs. The Jira CSV import/export that the first build already contains stays exactly as it is: do not extend it and do not remove it.
- Back end first within each phase (so the API is real), then the Flutter screens against it, then tests.
- After each phase: update `docs/HANDOFF.md` (status · run · built · not built · next) and `docs/API.md` (endpoints with one example each), and run `make test` and `make analyze`.
- Commit at the end of every phase on branch `main` with message `phase N: <summary>`.
- Keep files small: a handler, service or cubit over ~300 lines should be split by sub-feature.
- Ask Bert only when a choice is irreversible and the spec does not decide it. Otherwise decide, note the decision in `HANDOFF.md` under "Decisions", and continue.
- **External services (Phases 8–8c):** Slack (app, bot token, signing secret, a public HTTPS address) and an LLM provider key are set up by Bert. If they are not available when you get there, build the Slack and LLM clients behind interfaces with in-memory fakes, run the tests against the fakes, and list every acceptance step that needs the real service as `pending: needs Slack` or `pending: needs LLM` in `HANDOFF.md`. Do not stop the build for them.

## Phases

### Phase 1 — Skeleton & people
Backend: `cmd/server`, `config`, `database` (connect + automigrate + seed), `common`, `middleware`, features `auth` (magic link + Google, JWT, `X-Device-Id`), `users` (`/me`, export, delete), `workspaces` (including `timezone`, defaulted from the creator's timezone), `invitations` (create, list, resend, revoke, accept; email via the same mail provider as magic links; 7-day expiry; project-scoped guests), `tokens` (personal API tokens, hashed at rest, `Bearer slate_…` accepted by the auth middleware with the token's user and scope; scope values `read | read_write | agent`, where `agent` is enforced in Phase 8b), the `user_identities` table. Makefile, `.env.example`, `README.md` (run instructions).
Frontend: app shell, theme (light/dark), router with auth guard, `auth` (sign-in, verify, "Open the sign-in link" in dev), `workspace` (create, switcher, settings, People page with roles, invitations list with resend/revoke, API tokens page showing a token once).
Accept: sign in with a fresh email → create workspace "Betty" → invite a second email as member → sign in as it in another browser → accept invitation → both see People with the right roles; a `read_write` token created in settings can `GET /me` with curl.

### Phase 2 — Projects & items
Backend: `projects` (CRUD, key generation `BAG-42` with `next_item_number` under a row lock, sections, settings including the `hours` points scale where tickets are sized 4 or 8 and points equal budgeted hours, archive), `project_members` (with `role_in_project` and `acknowledged_at`), `labels`, `items` (CRUD, filters, `move`, `bulk`, `quick` with the quick-add grammar parser in `items/quick.go` + unit tests, sub-items, links, flags, nullable `jira_key` unused), `comments` (with @mention extraction and `source` / `source_ref`), `attachments` (disk by default, 10 MB, jpg/png/pdf/docx), `activity` (every field change recorded in the service layer with old/new, and `actor_token_id`), `search` (tsvector).
Frontend: `projects` (list, create with three fields: name, key auto-suggested, color), `board` (five columns, drag-and-drop, blocked edge, verification shield, filter chips, swimlane toggle), `list` (dense table, inline edit, bulk bar), `items` (detail panel as a sub-route, create sheet, quick-add bar with live chips, comments, attachments with paste-to-upload, activity), `search` (`/`).
Accept: create project BAG → quick-add `Fix login redirect #bug !high @me 3pts` → it appears in Backlog as a bug, high, 3 points, assigned → drag to Doing → activity shows the status change → add a comment with an @mention → upload a screenshot → open `/w/betty/i/BAG-1` directly in a new tab (`http://localhost:3030/w/betty/i/BAG-1`) and see the item page.

### Phase 3 — Sprints & My Work
Backend: `sprints` (CRUD, `start` refusing a second active sprint with `sprint_active`, `close` with carry-over to a new sprint of the same length or to backlog, planned/completed snapshots, velocity over last 3 closed, burndown computed from activity, health state), `sprint_commitments` (written on `start`: each assignee's committed points and item count, SPEC §3.6), workspace-level sprints, `dashboard` → `GET /workspaces/:ws/my-work`.
Frontend: `sprints` (active board, planning two-pane with points total vs average velocity and amber over-commit shading, close dialog listing unfinished items with per-item choice, closed sprints with velocity bar chart), `my_work` (tiles + Next up + Inbox-to-triage). Also in this phase: **@mention autocomplete** in the comment box and the description editor (typing `@` after a space or at the start opens a dropdown of workspace members, guests excluded; filter as you type by name or email; arrow keys + Enter or tap to pick; inserts `@FirstName`, or the email local part when two members share a first name; no backend change, it reads the existing members list).
Accept: create a 10-day sprint with a goal → plan 3 items (8 points) → start → a `sprint_commitments` row exists for each assignee, and reassigning an item mid-sprint does not change it → move one to Done → burndown shows the drop and health says on track/behind correctly → close with carry-over → a new 10-day sprint exists holding the two unfinished items → velocity page shows 3 completed of 8 planned. Type `@` in a comment → the member dropdown appears, narrows as you type, and picking a name inserts it and notifies that person.

### Phase 4 — Kinds: goals, inbox, intake, debt, verification
Backend: goal progress (`items/goals.go`), `triage`, `vote`, `intake` (public token endpoint, IP rate limit, optional attachment), verification (`verify`, project default for bugs), Overview endpoint with bugs-by-severity and debt register.
Frontend: `goals` (cards with progress and children), `inbox` (votes, accept/later/decline), `intake` (public page without auth, also reachable on mobile), `overview` (progress, sprint card with burndown, goals, bugs, debt, activity, members), verification button on done items with the flag, kind chip switcher on the item panel.
Accept: enable intake on BAG → open the public link in a private window → submit a suggestion with a screenshot → it appears in Inbox with source "form" → a member votes → lead accepts as feature → it keeps its votes and comment history → create goal "Launch Madison" with two child tasks, finish one → goal shows 50% (or the points-weighted figure, and the UI says which) → mark a bug done with verification on → it appears under "Waiting on me" for another member → verify → verified_by recorded.

### Phase 5 — Dashboards, calendar, notifications, digest
Backend: `dashboard` workspace tiles (overdue, blocked, per-project sprint health, workload with overloaded rule, activity trend 30 days, stale items 7+ days), `notifications` (assigned, mentioned, commented, watched status change, verification requested, invitation accepted), `digest` (ticker, per-workspace `digest_hour`, email to opted-in members, Slack webhook if set; deterministic text, no LLM).
Frontend: `dashboard`, `calendar` (month, items by due date, sprint bands), `notifications` (bell, list, mark read), stale-item "Still relevant?" actions, digest opt-in on profile.
Accept: with two projects and one sprint each, the workspace dashboard shows both sprint healths; set `digest_hour` to the next minute (dev override `DIGEST_RUN_NOW=true` is acceptable) and see the digest in the mail log and posted to a test Slack webhook; mention a user → bell count increments for them.

### Phase 6 — Doors: JSON and Markdown export
Backend: `exports` (`export.json` of the whole project, `export.md` as `PROJECT.md`), and `DELETE /me` exporting the user's data first. Personal API tokens already exist from Phase 1. **Jira:** a Jira CSV import/export was already built in the first build (see HANDOFF.md). It stays as it is: do not extend it, add no Jira sync, and build nothing else from SPEC §11.
Frontend: export buttons on Overview and List.
Accept: `export.md` opens as a readable `PROJECT.md` (overview, goals, active sprint, open items by status); `export.json` contains items, sprints, comments and attachment URLs; `DELETE /me` returns the export before deleting.

### Phase 7 — Polish
Keyboard shortcuts (`C` new, `/` search, `⌘K` palette with commands: new item, go to project, start/close sprint, switch workspace, toggle theme), mobile bottom nav and full-page item view, empty states with one action each, dark theme pass, performance check with a seeded 5 000-item project (`make seed-demo`), analyzer and tests green, `HANDOFF.md` final.
Accept: the full walk-through below passes on desktop web and on a phone via `make web-lan`.

### Phase 8 — Check-ins & performance (SPEC §10.1–10.14)
Build exactly what `SPEC.md` §10.13 specifies: `checkins` and `performance` features, the per-project check-in settings and roster, signals added to the digest ticker, the lead-only Team and Members panels on the Overview, the `performance_visibility` setting (`lead_only` default, `team` with the reduced view), the per-person summary with delivered points and commitment rate side by side, the weekly report export, the join notice, and the Slack `/slate checkin` command.
Rules to keep in mind: no composite score, no grade, no view log, rank shown to members only when the lead sets `performance_visibility = team` (then on the Members panel and each member's Me page) and never in exported reports, the Team summary hidden below 3 members.
Accept: the acceptance list in SPEC §10.13.

### Phase 8b — Agent & connector ingestion (SPEC §10.15)
Build what §10.15.10 specifies: the `agent` token scope enforced in the auth middleware, `POST /projects/:p/checkins/import` (dry run, idempotent on `source_ref`, unmatched reporting), the `reports` feature, missed-slot derivation, and `backend/cmd/mcp` with the eight tools. Also write `docs/agents/standup.md`, the prompt for the scheduled standup run in §10.15.8, so it is versioned with the spec.
Accept: the acceptance list in SPEC §10.15.10.

### Phase 8c — Prompts & follow-ups (SPEC §10.16)
Build what §10.16.11 specifies: the `prompts` feature with its templates, limits and suppression reasons, the Slack DM sender and Events handler, reply parsing with output validation, the optional ticket comment, `PROMPTS=off|deterministic|auto`, the LLM client with two model slots, and `make eval-standup` with a placeholder fixture `docs/fixtures/standup-posts.jsonl` of about 30 synthetic labelled posts (Bert replaces it with real posts later).
Accept: the acceptance list in SPEC §10.16.11.

## Full acceptance walk-through (run after Phase 7, ~25 minutes)
1. Sign in by magic link; create workspace; invite a member and a guest scoped to one project; both accept.
2. Create project with key; add six items by quick-add covering all seven kinds (goal via the form); label two; link one as a sub-item.
3. Plan and start a 7-day sprint over-committed vs. velocity (amber); move items across the board; block one with a reason; verify a done bug.
4. Submit a suggestion through the public intake page; vote; accept it as a feature; see it in the sprint planning backlog.
5. Open My Work: overdue, blocked, waiting-on-me and mentions are correct for each of the three users.
6. Close the sprint with carry-over; check velocity and the new sprint.
7. Overview shows progress, goals, bugs by severity, debt register, activity.
8. Export JSON and Markdown; `PROJECT.md` reads well.
9. Use a personal token with curl to create an item and move it; the activity log names the token.
10. Receive the daily digest by mail log and Slack.
11. Repeat 2–5 on a phone.
12. Run the acceptance lists of Phases 8, 8b and 8c in SPEC §10.13, §10.15.10 and §10.16.11 (steps that need real Slack or LLM access may be marked pending in `HANDOFF.md`).

## Definition of done for the whole build
`make db && make api` and `make web` run from a clean clone with only `.env` copied; `make test` and `make analyze` are clean; `docs/HANDOFF.md` and `docs/API.md` are current; nothing from the "deliberately not built" lists (SPEC §4, §10.12, §10.17) exists in the code, and nothing from SPEC §11 beyond the Jira CSV import/export that the first build already contains (not extended); no ranking is visible to members unless a lead has set `performance_visibility = team`; Slate records no view of any performance page.
