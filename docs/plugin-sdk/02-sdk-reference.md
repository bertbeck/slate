# Slate plugin SDK reference (v0.1.0)

A Slate plugin adds a feature without access to Slate's source. It talks to Slate only through the SDK:

| Part | Where | Depends on |
| --- | --- | --- |
| Go SDK | `sdk/go/slate-sdk` (module `github.com/bertbeck/slate_dev/sdk/go/slate-sdk`, package `slatesdk`) | Go standard library only |
| Go test host | `sdk/go/slate-sdk/sdktest`: a light single-plugin host for unit tests | the Go SDK |
| Flutter SDK | `sdk/flutter/slate_sdk` (package `slate_sdk`) | Flutter only |
| Mock core and staging API | `sandbox/mock-core`, `sandbox/staging` | the Go SDK |
| Contract tests | `sandbox/contract-tests` | the Go SDK, mock core |
| Sandbox app | `sandbox/flutter_host` | Flutter, `http`, the Flutter SDK |
| Sample plugin | `plugins/time-tracker` (Go), `plugins/time-tracker/flutter` (Dart), `plugins/time-tracker/contract` (contract test) | the SDKs only |

`make sdk-check` (`scripts/check-plugin-boundaries.sh`) fails the build if the SDK or a plugin imports Slate core code, in Go or Dart. The Go SDK and plugin also each have a `boundary_test.go`.

## How it fits together

1. A plugin implements `slatesdk.Plugin` and ships a `plugin.json` manifest (embedded with `go:embed`).
2. The plugin is **compiled into** Slate after review. Slate's build links it automatically using two naming rules:
    - **Go:** the module root package exports `New()`, returning a `slatesdk.Plugin`.
    - **Dart:** the main library `flutter/lib/<package>.dart` defines a top-level `SlatePlugin slatePlugin()`.

    There is no dynamic loading in v0.1. In the sandbox, you add your plugin yourself (see 03-sandbox-guide.md).
3. At start-up, Slate loads the plugins named in the **`PLUGINS`** environment variable (comma-separated, empty by default = off). It validates each manifest and calls `Init(ctx, host)`. A plugin that fails validation or `Init` is logged and skipped; Slate still starts.
4. During `Init`, the plugin registers routes and event handlers through the `Host`. The host refuses anything the manifest does not declare.
5. The Flutter app asks `GET /api/v1/workspaces/{ws}/plugins` which plugins are enabled. It shows a plugin's UI slots only if the plugin is enabled **and** the slot is declared in its manifest.

## Plugin interface (Go)

```go
type Plugin interface {
    ID() string          // "time-tracker"; must match plugin.json
    Name() string
    Version() string     // the plugin's own semver
    SDKVersion() string  // SDK version it was built for, e.g. "0.1.0"
    Manifest() []byte    // raw plugin.json
    Init(ctx context.Context, host Host) error
    Shutdown(ctx context.Context) error
}
```

`Shutdown` takes a context and returns an error so that Slate can bound and log it.

## The Host: everything a plugin can touch

| Method | Needs scope | Notes |
| --- | --- | --- |
| `Items().Get(ctx, key)`, `Items().List(ctx, ItemQuery)` | `items:read` | Read-only. Returns `slatesdk.Item`, a stable DTO, not Slate's internal model. |
| `Projects().Get(ctx, key)`, `Projects().List(ctx)` | `projects:read` | Read-only. |
| `Members().List(ctx)` | `members:read` | Name and role only (no email). Guests are refused. |
| `Events().Subscribe(type, handler)` | event listed in `events` | See [Events](#events). |
| `Storage().Get/Set/Delete/List` | `storage` | Key-value, namespaced **per plugin and per workspace**. Keys 1–200 characters, values ≤ 64 KiB. `List(prefix)` is sorted by key. |
| `Routes().Handle(method, pattern, handler)` | route listed in `routes` | Standard `net/http`, Go 1.22 `ServeMux` patterns (`/items/{key}/start`, `r.PathValue("key")`). |
| `Settings().Get(ctx)` | `settings:read` | Admin-set values merged over the manifest defaults. |
| `Logger()` | none | `*slog.Logger` tagged with the plugin ID. |

There is no write access to core data in v0.1. A plugin stores its own data in `Storage`.

### Who a call runs as

Every data call takes a `context.Context`. Slate decides permissions from that context:

| Where you are | Pass | The call runs as |
| --- | --- | --- |
| Inside a route handler | `r.Context()` | The **signed-in user**, with their workspace role and project visibility. |
| Inside an event handler | the handler's `ctx` | **The plugin itself** (read-only, admin-level visibility), limited to the event's workspace. |

`slatesdk.CallerFrom(ctx)` tells the plugin who is calling (`UserID`, `Name`, `WorkspaceID`, `Role`, `System`). The host never trusts a caller that a plugin puts into a context itself: it uses its own private identity, so a plugin cannot act as another user or another workspace.

### Errors

Compare with `errors.Is`: `ErrNotFound`, `ErrForbidden`, `ErrNotDeclared`, `ErrNoWorkspace` (no caller in the context), `ErrTooLarge`. `slatesdk.WriteHostError(w, err)` maps them to HTTP 404, 403, 400 or 500 in Slate's error shape `{"error":{"code","message"}}`. `WriteJSON` and `WriteError` write normal responses.

## Manifest: `plugin.json`

```json
{
  "id": "time-tracker",
  "name": "Time Tracker",
  "version": "0.1.0",
  "sdkVersion": "0.1.0",
  "description": "optional",
  "scopes": ["items:read", "projects:read", "storage", "settings:read"],
  "events": ["item.status_changed"],
  "routes": [{ "method": "POST", "path": "/items/{key}/start" }],
  "ui": [{ "slot": "item.side_panel", "id": "timer", "label": "Time" }],
  "settings": [{ "key": "max_hours_per_entry", "type": "int", "label": "Cap a single entry at (hours)", "default": 12 }]
}
```

| Field | Rules |
| --- | --- |
| `id` | 2–40 characters: lowercase letters, digits, `-`; starts with a letter. Must equal `Plugin.ID()`. |
| `version`, `sdkVersion` | `MAJOR.MINOR.PATCH`. `sdkVersion` must pass the [versioning policy](#versioning-policy). |
| `scopes` | Any of `items:read`, `projects:read`, `members:read`, `storage`, `settings:read`. |
| `events` | Any of the [event types](#events). |
| `routes` | Method `GET`, `POST`, `PUT`, `PATCH` or `DELETE`; path starts with `/`, no `..`, spaces, `?` or `#`; no duplicates. Registration must match **exactly** (same method and pattern string). |
| `ui` | `slot` is one of the [UI slots](#ui-slots); `id` uses the same rules as the plugin ID. |
| `settings` | `key`: lowercase letters, digits, `_`. `type`: `string`, `bool` or `int`. Declaring settings requires `settings:read`. |

Unknown fields are rejected. `slatesdk.ParseManifest` performs the same validation Slate does.

## Events

Events are sent **after the change is committed**, in order, on a background worker, so a slow plugin never blocks a user's request. Each handler gets a 10-second timeout. Errors and panics are logged and never affect Slate. There is no retry in v0.1.

| Type | Sent when | Payload (decode with) |
| --- | --- | --- |
| `item.created` | An item is created (not by import). | `ItemEventData` (`DecodeItem`) |
| `item.updated` | An edit, board move or bulk edit changed at least one field. | `ItemEventData` with `fields` (`DecodeItem`) |
| `item.status_changed` | The status moved (also sends `item.updated`). | `StatusChangedData{item_key, project_key, from, to}` (`DecodeStatusChanged`) |
| `comment.created` | A comment is posted. | `CommentEventData{item_key, comment_id, excerpt}` (`DecodeComment`) |
| `sprint.started` | A sprint is started. | `SprintEventData{sprint_id, name, project_key}` (`DecodeSprint`) |
| `sprint.completed` | A sprint is closed. | `SprintEventData` (`DecodeSprint`) |

Every event also has `workspace_id`, `actor_id`, `actor_name` and `at`.

Known gaps in v0.1: sprint carry-over at close does not send `item.updated` for each moved item, and triage, verify and delete send no events.

## HTTP routes

A plugin route `/items/{key}/start` is served at:

```
/api/v1/workspaces/{ws}/plugins/{pluginId}/items/{key}/start
```

Before the plugin sees a request, Slate has already checked sign-in, workspace membership and API-token limits. Read-only API tokens may only send `GET`. Request bodies are capped at 1 MiB.

Slate also provides two routes for every plugin:

| Route | Who | Does |
| --- | --- | --- |
| `GET /api/v1/workspaces/{ws}/plugins` | Members | Lists enabled plugins with their `ui` and `settings` schema. |
| `GET` / `PUT /api/v1/workspaces/{ws}/plugins/{id}/_settings` | Read: members. Write: admins, signed in as a person (not a token). | Reads or saves `{schema, values}`. Values are checked against the schema. |

## UI slots (Flutter)

| Slot (`ui[].slot`) | `SlatePlugin` method | Where it shows |
| --- | --- | --- |
| `item.side_panel` | `buildItemSidePanel(context, host, SlateItemRef)` | Item page, under the properties column. |
| `project.tab` | `projectTabs(host)` → `List<SlateProjectTab>` | A tab on every project. Its URL is `/w/{ws}/p/{key}/x.{pluginId}.{tabId}`. |
| `workspace.settings` | `buildWorkspaceSettings(context, host)` | Workspace settings page. Plugins with a `settings` schema also get a generic editor there automatically (admins edit, others read). |
| `sidebar.nav` | `navEntries(host)` → `List<SlateNavEntry>` | A "PLUGINS" section in the sidebar, opening `/w/{ws}/x/{pluginId}/{entryId}`. |

The other Flutter types:

| Type | What it is |
| --- | --- |
| `SlateContext` | `workspaceSlug`, `userId`, `role`, `isAdmin`, `canWrite`, and `apiFor(pluginId)` → `PluginApi`. |
| `PluginApi` | `get`, `post`, `put`, `delete`, `settings`, `saveSettings`. It can only reach `/workspaces/{ws}/plugins/{id}/...`; other paths throw. Errors arrive as `SlateApiException(status, code, message)`. |
| `SlateTransport` | Slate's app provides it, so the SDK has no HTTP dependency. Tests use a fake. |
| `SlatePluginRegistry` | Validates ids and SDK versions at start-up. |
| `SlateTokens` | Brand colour, radii, spacing, `sectionTitle`, `figure`, `muted`, `cardShape`. Plugins match Slate's look without importing it. |

## Versioning policy

- The SDK follows semver. `slatesdk.Version` and `slateSdkVersion` are both `0.1.0`.
- A plugin built for SDK `X.Y.Z` runs on a Slate SDK `A.B.C` when the major versions are equal, the plugin's version is **not newer** than Slate's, and, while the SDK is 0.x, the **minor version is also equal**. In 0.x, minor releases may break things.
- From 1.0: additive changes (new events, scopes, slots, DTO fields) are minor releases; anything that removes or changes behaviour is a major release.
- Slate refuses an incompatible plugin at start-up with a clear log line; the Flutter registry throws on `register`.

## Enabling a plugin

| Where | How |
| --- | --- |
| Sandbox | All compiled-in plugins load by default; `PLUGINS=time-tracker make sandbox-run` limits it. |
| Slate | A Slate maintainer sets `PLUGINS=time-tracker` on the server and restarts. |
| Off | Remove it. The plugin's routes return 404, its UI disappears, and its stored data stays in `plugin_kv` / `plugin_settings` until deleted. |

Slate creates the two tables `plugin_kv` and `plugin_settings` on start-up whether or not any plugin is enabled.

## v0.1 limitations (by design, see 01-core-vs-plugins.md)

- **Trust model:** compiled-in plugins run in Slate's process. The host API, the manifest and the import checks are the boundary; there is no runtime sandbox. A plugin could still call `net/http` or read files directly, so code review is required before a plugin is compiled in.
- No write API for core data, no file storage, no scheduled jobs, no per-workspace on/off switch (`PLUGINS` is server-wide).
- Plugin data is not yet removed when a workspace or user is deleted, and is not included in account data exports.
