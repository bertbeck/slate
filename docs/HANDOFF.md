# HANDOFF — Slate build status

_Last updated 2026-10-09 by Sonnet 5.5._

## Status
- **Backend (Go):** built and tested end to end against Postgres: sign-in (magic link), workspaces, invitations and roles, API tokens, projects, items (all seven kinds), quick-add, comments/mentions, attachments (signed URLs), triage/votes/verification, sprints (start/close/carry-over/velocity/burndown), My Work, workspace dashboard, project overview, calendar, public intake form, notifications. `go test ./...` passes (needs `TEST_DATABASE_URL`).
- **Frontend (Flutter):** all screens below are written but **have never been compiled** (the build sandbox has no Flutter SDK). Expect a first round of `flutter analyze` fixes. Syntax was checked with a parser and the code was read through once for type errors.
- **Also built (backend + UI):** Jira CSV import (dry-run report → confirm, upsert on Jira key, sprints by name, comments, parent links, wiki-markup → Markdown), CSV (Jira layout) / JSON / Markdown export, daily digest (email + Slack, per-workspace hour and timezone, "send now"), Cmd/Ctrl+K palette.
- **Not built yet:** `make seed-demo` (5,000-item performance check), Google sign-in button (backend endpoint exists), `/` and `C` single-key shortcuts, mobile full-page polish pass, dark-theme pass.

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
