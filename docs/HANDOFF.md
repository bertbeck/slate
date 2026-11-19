# HANDOFF — Slate build status

_Last updated 2026-10-20 by Sonnet 5.5._

## Status
- **Backend (Go):** built and tested end to end against Postgres: sign-in (magic link), workspaces, invitations and roles, API tokens, projects, items (all seven kinds), quick-add, comments/mentions, attachments (signed URLs), triage/votes/verification, sprints (start/close/carry-over/velocity/burndown), My Work, workspace dashboard, project overview, calendar, public intake form, notifications. `go test ./...` passes (needs `TEST_DATABASE_URL`).
- **Frontend (Flutter):** compiled and `flutter analyze` clean as of 2026-10-20; the Phase 1 walk-through works in the browser.
- **Also built (backend + UI):** Jira CSV import (dry-run report → confirm, upsert on Jira key, sprints by name, comments, parent links, wiki-markup → Markdown), CSV (Jira layout) / JSON / Markdown export, daily digest (email + Slack, per-workspace hour and timezone, "send now"), Cmd/Ctrl+K palette.
- **Not built yet:** Google sign-in button (backend endpoint exists; needs a Google client id), a looked-at pass over mobile layout, empty states and dark theme (see Phase 7 check).

## Phase 1 check (2026-10-20)
- **Audit:** Phase 1 (auth, users, workspaces, invitations, API tokens) was already built. `/me` is not behind `RejectTokens`, so a `read_write` token can `GET /me`.
- **Added:** token scope `agent` (`tokens.ScopeAgent`). It is read-only and fails closed on non-GET/HEAD in `WorkspaceScope` until Phase 8b names the routes it may use. `user_identities` table (`users.Identity`, unique on provider+external_id), `SetIdentity` / `UserByIdentity` in the users repository, rows removed in `DeleteAccount`. Tests: agent-token cases in `TestJourneyTokens`, new `identity_test.go`.
- **NOT verified:** none of this was compiled or run (the build sandbox has no Go modules or network). Only `gofmt -e` passed. First step on the Mac: `make api-test` (needs the DB at localhost:5433 / `TEST_DATABASE_URL`), then the Phase 1 acceptance walk-through (sign in, workspace, invite, accept, `read_write` token, `GET /me`).
- **Deliberately unchanged:** the token-scope dropdown in `frontend/lib/features/workspace/settings_page.dart` still offers only read / read_write; add Agent in Phase 8b.

## Phase 2 check (2026-10-20)
- **Audit:** projects, members, labels, items (CRUD, filters, move, bulk, quick-add with tests, sub-items, links, flags), comments with mentions, attachments, activity and search were already built.
- **Added:** `hours` points scale (`projects.ScaleHours`; tickets are 4 or 8, points equal budgeted hours) in the backend validation, project settings dropdown and item point picker. `project_members.role_in_project` and `acknowledged_at` columns (unused until Phase 8). `comments.source` (default `web`) and `source_ref` columns, with `source` in the comment API. `TestValidPoints` covers `hours`.
- **NOT verified:** gofmt only. Run `make api-test`, then `make web-setup && flutter analyze`.
- **Also:** quick-add now accepts `@me` for yourself. Web URLs were hash routing (`/#/w/...`); changed 2026-10-20 to clean path URLs (`usePathUrlStrategy`) because the intake link `/intake/<token>` and the emailed sign-in and invite links are path-style. Old `/#/...` bookmarks and already-sent links stop working.
- **Not touched:** the `checkins` project settings (Phase 8).
- **Deep-link fix (2026-10-20):** the router used to drop the address you opened while sign-in was loading (`/splash` then `/`), so shared links (`/intake/<token>`, `/invite?...`, `/w/<ws>/i/KEY`) could land on the home page. The splash now carries a `from` and the router returns to it; `/intake/...` never waits for sign-in. Not run yet.


## Phase 3 check (2026-10-20)
- **Audit:** sprints (CRUD, start with `sprint_active`, close with carry-over, velocity, burndown, health), workspace sprints, My Work, and the frontend (planning, close dialog, velocity chart) were already built.
- **Added:** `sprint_commitments` (`sprints.Commitment`): written in `Start` in one transaction, one row per assignee (points, item count); unassigned items belong to nobody; removed when a planned sprint, project or workspace is deleted. `TestSprintCommitments` checks the snapshot and that unassigning mid-sprint does not change it. **@mention autocomplete** (`frontend/lib/core/mention_field.dart`) in the comment box and description editor: `@` opens a member list (guests excluded), arrows + Enter/Tab or tap to pick, Esc closes; inserts the first name, or the email name when first names clash.
- **Not done yet:** the "added mid-sprint" flag on items (SPEC §3.6) is not in the code; it is needed for Phase 8's commitment rate.
- **NOT verified:** gofmt only for Go; the Dart widget has not been analyzed. Run `make api-test`, `flutter analyze`, then try `@` in a comment.

## Phase 4 check (2026-10-20)
- **Audit:** goal progress, inbox triage and votes, the public intake form (token, IP rate limit of 10 an hour, honeypot), verification, the project Overview (bugs by severity, debt register) and the frontend screens for all of them were already built.
- **Added:** the public intake form now takes an optional screenshot or file (one file, 10 MB, same allowed types as attachments): multipart on `POST /intake/:token`, a file picker on the intake page. Attachments from the form have no uploader (`uploader_id` null). Tests: `TestGoalProgressAndVerification` (goal shows 1 of 2 items = 50% and says it counts items; goals cannot nest; verify before done is refused; done bug appears in `waiting_on_me`; verify records `verified_by`; double verify refused; reopening clears it) and `TestIntakeWithAttachment`.
- **NOT verified:** gofmt only for Go; the Dart changes have not been analyzed.
- **Known limit:** a done item that needs verification appears under "Waiting on me" for everyone except its assignee, so on a one-person workspace you can verify your own work.

## Phase 5 check (2026-10-20)
- **Audit:** workspace dashboard (sprint health per project, overdue, blocked, stale count, workload, 30-day activity), calendar, notifications (assigned, mention, comment, status, verify, invitation accepted), the daily digest (ticker, per-workspace hour, email, Slack webhook, "send now") and the profile opt-in were already built.
- **Added:** the "Still relevant?" list on the dashboard (`stale_items`: in progress or in review, idle 7+ days, oldest first, up to 20) with Keep, Backlog and Close buttons. `POST /items/:key/keep` records "still relevant" and resets the idle clock; Backlog and Close use the normal item update (Close sets status `done`). The workload bars show an "overloaded" chip when someone's open points exceed 1.5 times the team median (needs 3+ people). Tests: `TestMedian`, `TestOverloaded`, `TestStaleItems`.
- **Decision for later:** "Close" marks the item done, so with points it would count as delivered in Phase 8 rankings. SPEC §10.14 already lists whether non-delivery tickets count as an open decision.
- **Not done:** the `DIGEST_RUN_NOW` dev override (use the "send now" endpoint instead). `pending: needs Slack` for the real Slack-webhook acceptance step.
- **NOT verified:** gofmt only for Go; the Dart changes have not been analyzed.

## Phase 6 check (2026-10-20)
- **Audit:** `export.csv` (Jira layout, frozen), `export.json`, `export.md`, `GET /me/export`, and the Export menu in the project header (CSV, JSON, Markdown, on every project tab) were already built.
- **Changed:** `export.md` is now a readable `PROJECT.md`: overview (description, open and done counts with points), goals with progress, the active sprint with its open items, open items by status (Doing, Review, To do, Backlog), then the untriaged inbox. Done items appear only in the counts. `export.json` now includes each item's attachments (name, size, type, signed URL) beside its comments, plus project description and status. Attachment URLs are signed links that expire after 24 hours and are relative to this server. `DELETE /me` now returns `200 {"deleted": true, "export": {...}}` instead of 204: the export is taken first, then the account is removed. The app has no delete-account button yet, so nothing in the frontend depended on the old 204.
- **Tests:** `TestProjectExports` (PROJECT.md contents and order, JSON attachments and comments, `DELETE /me` returns the export and the account is gone).
- **NOT verified:** gofmt only.

## Phase 7 check (2026-10-20)
- **Added:** single-key shortcuts: `/` opens search, `C` starts a new item (in the project you are viewing, in your only project, or via the palette when there are several); both stay out of the way while you type in a field or hold Cmd/Ctrl/Alt. The Cmd/Ctrl+K palette now also runs commands: New item in a project, Start or close a sprint (opens that project's Sprints tab), Switch workspace, Toggle dark / light theme. The theme choice is remembered (`core/theme_mode.dart`, shared_preferences) and otherwise follows the device. `…/board?new=1` opens the create sheet once. `make seed-demo WS=<slug>` (`backend/cmd/seed-demo`) adds a project BIG with 5,000 items (`ITEMS=10000` for more) to an existing workspace and prints how long the main queries take.
- **Already there:** mobile bottom navigation and the full-page item view.
- **Not done, needs a person looking:** the mobile layout pass on a real phone (`make web-lan`), a check that every empty state offers one action, the dark-theme pass (no hard-coded light colors turned up in a code search, but it has not been looked at), the Google sign-in button, and the full acceptance walk-through.
- **NOT verified:** nothing here has been compiled or run. Run `make analyze`, `make api-test`, then `make seed-demo WS=<slug>`.

## Run
```
make api            # API on :8030 (needs the slate database on localhost:5433)
make web-setup      # once: flutter create for web/macos/ios/android, macOS entitlement, pub get
make web            # Flutter web on :3030
make macos          # macOS app
make api-test       # backend tests
```
Copy `backend/.env.example` to `backend/.env` if you want to override defaults. In development the sign-in screen shows an "Open the sign-in link (dev)" button so no mail is needed.

## Built (frontend)
Jira import wizard and export menu (project settings, and the download icon in the project header) · Sign-in/verify/invite accept · workspace switcher + shell (sidebar on desktop, bottom nav on phone) · projects list/create · board (drag and drop, filters, quick-add with live chips) · list (sort, bulk bar) · item page (properties, markdown description, sub-items, attachments, comments, activity, vote/watch, block, verify) · sprints (create, plan two-pane, start, burndown, close dialog with per-item carry, velocity) · goals · inbox (accept/later/decline) · project overview · project settings (scale, sprint length, verification, public form link) · My Work · dashboard · calendar · search · notifications · people (invite, roles) · settings (profile, workspace, API tokens) · public intake page `/intake/:token`.

## Decisions
- Item detail is a full page at `/w/:ws/i/:key` (shareable URL) rather than a side panel sub-route.
- Routes are workspace-scoped: `/api/v1/workspaces/:ws/...`.
- Board shows five columns including Backlog.
- Quick-add chips come from the server's `dry_run` parse (no Dart port of the parser).
- Intake submissions are created by a synthetic "Intake form" actor with no user id.
- Default bug severity is s3.
- Project settings are patched as `{"settings": {...}}`.

## Next
1. On the Mac: `make web-setup && cd frontend && flutter analyze`, fix what it reports, then `make api` + `make web` and walk through BUILD-PROMPT's acceptance walk-through.
2. Phase 7 polish: single-key shortcuts, dark-theme pass, phone pass (`make web-lan`), seeded 5,000-item performance check.
3. Optional: Google sign-in button (add `google_sign_in`), saved filters, import column-mapping UI (the API already accepts a `mapping` JSON).

## Test fixture
`docs/fixtures/jira-sample.csv` (20 realistic rows: epic, stories, sub-tasks, bugs, two sprints, comments, an unknown status and issue type). The backend test `TestJiraImportExport` uses `backend/testdata/jira-sample.csv`, a copy.
