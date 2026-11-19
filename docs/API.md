# Slate API

Base: `/api/v1`. Auth: `Authorization: Bearer <jwt or slate_token>`, plus `X-Device-Id`. Errors: `{"error":{"code","message"}}`. Lists: `{"data":[...],"page":{...}}`.

Workspace-scoped routes are under `/workspaces/:ws`.

```
POST /auth/magic-link
POST /auth/verify
POST /auth/google
POST /auth/logout
GET /me
PATCH /me
GET /me/export
DELETE /me
GET /invitations/preview
POST /invitations/accept
GET /files/:id
GET /projects/:p/items
POST /projects/:p/items
POST /projects/:p/items/quick
POST /projects/:p/items/bulk
GET /projects/:p/activity
GET /items/:key
PATCH /items/:key
DELETE /items/:key
POST /items/:key/move
POST /items/:key/verify
POST /items/:key/vote
DELETE /items/:key/vote
POST /items/:key/triage
POST /items/:key/watch
DELETE /items/:key/watch
GET /items/:key/comments
POST /items/:key/comments
PATCH /items/:key/comments/:id
DELETE /items/:key/comments/:id
POST /items/:key/attachments
DELETE /attachments/:id
GET /search
GET /projects
POST /projects
GET /projects/:p
PATCH /projects/:p
DELETE /projects/:p
GET /projects/:p/members
POST /projects/:p/members
DELETE /projects/:p/members/:user
POST /projects/:p/intake
GET /labels
POST /labels
PATCH /labels/:id
DELETE /labels/:id
GET 
POST 
DELETE /:id
POST /workspaces
GET /workspaces
GET 
PATCH 
DELETE 
GET /members
PATCH /members/:user
DELETE /members/:user
POST /invitations
GET /invitations
POST /invitations/:id/resend
DELETE /invitations/:id
GET /notifications
POST /notifications/read
GET /projects/:p/sprints
POST /projects/:p/sprints
GET /projects/:p/velocity
GET /sprints
POST /sprints
GET /sprints/:id
PATCH /sprints/:id
DELETE /sprints/:id
POST /sprints/:id/start
POST /sprints/:id/close
GET /my-work
GET /dashboard
GET /projects/:p/overview
GET /calendar
GET /:token
POST /:token
GET /projects/:p/export.csv
GET /projects/:p/export.json
GET /projects/:p/export.md
POST /projects/:p/import
POST /digest/send
```

Routes after `/files/:id` are relative to `/workspaces/:ws`, except `/intake/:token` (public), `/me/notifications`, `/invitations/*` and `/workspaces` (create/list). Quick-add grammar: `Title #kind !prio @person 3pts ~sprint +label due:fri`.


## API tokens (scopes)
`POST /workspaces/:ws/tokens {name, scope}` with scope `read`, `read_write` or `agent`. The raw token (`slate_...`) is shown once. `agent` is read-only until Phase 8b. Tokens cannot create or delete tokens (people only). `GET /me` works with a token.

## Exports and account
`GET /workspaces/:ws/projects/:p/export.md` is a readable PROJECT.md; `export.json` holds the project, sprints, items with comments and attachment URLs (signed, 24 hours); `export.csv` is the Jira layout. `GET /me/export` returns your own data. `DELETE /me` returns `200 {"deleted": true, "export": {...}}` with the same data, then removes the account.
