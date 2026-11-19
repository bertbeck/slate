# Coding Conventions (shared with Confidence and Solvable)

These are the conventions already used in `~/projects/confidence` and `~/projects/world_problems`. Slate follows them exactly so the three repos look alike.

## Repo layout

```
project-manager/
├── backend/     Go 1.24 · Gin · GORM · Postgres   (module `slate`)
│   └── cmd/     server (the API and the web build) · mcp (the Slate MCP connector, SPEC §10.15.7)
├── frontend/    Flutter 3.35 · Cubit/Bloc · go_router (web + iOS + Android)
├── docs/        SPEC.md · BUILD-PROMPT.md · CONVENTIONS.md · API.md (generated during the build) · HANDOFF.md
│                agents/standup.md (prompt for the scheduled standup run) · fixtures/jira-sample.csv (exists) · fixtures/standup-posts.jsonl
└── Makefile     db · api · api-test · mcp · web-setup · web · web-lan · web-build · analyze · test · eval-standup
```

Ports and database (next free slots after Confidence :8020/:3020):
- API **:8030**, Flutter web **:3030**
- Postgres database **`slate`** on **localhost:5433** (Bert's SSH tunnel, `bert` role). Makefile default `DATABASE_URL=postgres://bert:bert-tenfins@localhost:5433/slate?sslmode=disable`; plain local alternative `postgres://postgres:postgres@localhost:5432/slate?sslmode=disable`.

## Backend

- **Feature-based.** `backend/internal/features/<feature>/` contains `model.go`, `repository.go`, `service.go`, `handler.go`, `routes.go`. Handlers bind and validate, services hold rules, repositories hold GORM. Features for Slate: `auth users workspaces invitations projects items sprints comments attachments activity notifications labels dashboard search imports exports intake tokens digest checkins performance reports prompts slack llm`. (`imports` already exists from the first build for the Jira CSV import; do not extend it, SPEC §11.)
- **Shared code** in `backend/internal/common` (`errors.go`, `response.go`, `pagination.go`, `types.go`), `internal/middleware` (request id, auth, device id, CORS, rate limit, recovery), `internal/config` (env → struct), `internal/database` (connect, automigrate, seed).
- `cmd/server/main.go` wires config → db → router → features → static web build. `cmd/mcp/main.go` is a small separate binary that wraps the REST API as MCP tools (stdio and streamable HTTP) and authenticates with a Slate personal token; it holds no business rules of its own.
- **Error envelope:** `{"error":{"code":"…","message":"…"}}` with codes `bad_request unauthorized forbidden not_found conflict rate_limited internal` (add `invitation_expired` and `sprint_active` for Slate). `common.Fail(c, err)` is the only way an error leaves a handler; 5xx are logged with `slog` and the request id.
- **List envelope:** `{"data":[…],"page":{"page":1,"size":50,"total":123}}`; `data` is never null (`[]`). Single objects are returned bare.
- **Headers:** every request carries `X-Device-Id`; signed-in requests carry `Authorization: Bearer <jwt>` (HS256, `JWT_SECRET`, 30-day) or a personal token `slate_…` with scope `read`, `read_write` or `agent`. Scope is enforced in the auth middleware and again in the service layer for writes.
- **Auth:** no passwords. Magic link (`MAIL_PROVIDER=log` prints the link and returns it as `dev_link` in development; `smtp` in production) + Google ID token (`GOOGLE_CLIENT_ID`; audience check skipped when empty in development).
- **Config:** `.env` via `godotenv`; `backend/.env.example` documents every variable with its default. `ENV=production` switches Gin to release mode, JSON logs, and refuses dev-only routes. Variables added for check-ins and prompts (all optional, all documented in `.env.example`): `PROMPTS` (`off|deterministic|auto`, default `off`), `LLM_PROVIDER`, `LLM_API_KEY`, `LLM_MODEL_FAST`, `LLM_MODEL_SUMMARY`, `SLACK_BOT_TOKEN`, `SLACK_SIGNING_SECRET`, `PUBLIC_BASE_URL`.
- **External services** (Slack, LLM provider) are used through small interfaces in `features/slack` and `features/llm`, with in-memory fakes for tests. Services never call the network directly.
- **IDs** are UUIDs (`google/uuid`); times are UTC `time.Time`, serialised RFC 3339; JSON field names are `snake_case`.
- **Migrations:** GORM `AutoMigrate` at boot plus idempotent seed (`SEED=true`).
- **Testing:** `go test ./...` with service-level unit tests (no DB) and one HTTP journey test against a test database when `TEST_DATABASE_URL` is set.
- Dependencies: `gin-gonic/gin`, `gin-contrib/cors`, `gorm.io/gorm` + `driver/postgres`, `golang-jwt/jwt/v5`, `google/uuid`, `joho/godotenv`. Add only what a feature needs (CSV: stdlib `encoding/csv`; Slack and the LLM provider: stdlib `net/http` and the Slack signing-secret HMAC check; the MCP server: a Go MCP SDK or a minimal JSON-RPC implementation, decided in Phase 8b and noted in `HANDOFF.md`).

## Frontend

- **Feature-based.** `frontend/lib/features/<feature>/` contains `cubit/` (cubit + state, `equatable`), `data/` (repository + DTO models), `view/` (page + widgets). Shared code in `lib/core/` (`network/api_client.dart` on `dio` with the device-id and bearer interceptors and the error-envelope mapper, `models/`, `widgets/`, `utils/`) and `lib/app/` (`router/` go_router, `theme/`).
- State: `flutter_bloc` Cubits only; no Riverpod, no setState for screen state. One cubit per screen or panel; repositories are injected through `RepositoryProvider`.
- Routing: `go_router` with typed paths (`/w/:ws`, `/w/:ws/p/:key/board`, `/w/:ws/i/:itemKey` is the full-page item view, so the URL is shareable (web uses clean path URLs via `usePathUrlStrategy`; the Go server falls back to `index.html` for them)), redirect guard on auth.
- API base from `--dart-define=API_BASE_URL` (default `http://localhost:8030/api/v1`); release web build uses `/api/v1`.
- Material 3, `google_fonts` Inter, responsive breakpoints 600 / 1000; `flutter_lints` clean (`make analyze`) before any handoff.
- Dependencies: `bloc flutter_bloc go_router dio equatable google_fonts shared_preferences url_launcher intl uuid google_sign_in file_picker` (+ `flutter_markdown` for descriptions). Dev: `flutter_lints bloc_test mocktail`.

## Product rules carried over
No passwords. Leaderboards and individual productivity figures are off by default and are a per-project option: the ranking is visible to the project lead only, unless that lead sets `performance_visibility = team`, in which case every member sees the ranking and their own position (SPEC §10.5). No composite productivity score exists. No confetti. Numbers are honest and say what they count. Slate does not log who views performance pages. Agents report and never decide: the `agent` token scope cannot change points, status, assignee or verification.

## Working practice
- Keep `docs/HANDOFF.md` updated at the end of every phase: status, how to run, what is built, what is deliberately not, next steps, and any acceptance steps marked `pending: needs Slack` or `pending: needs LLM`.
- Keep `docs/API.md` as the endpoint list with one example request/response per feature.
- Cloud-sandbox constraint: the Cowork sandbox cannot reach proxy.golang.org or pub.dev; Go builds borrow `~/go/pkg/mod` from the Mac, and `flutter analyze` must run on the Mac.
