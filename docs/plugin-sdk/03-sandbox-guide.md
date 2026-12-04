# Build your first Slate plugin in 30 minutes

This guide is for developers who have never seen Slate's source code, and don't need to. You build a small plugin, **Status Log**, that remembers every status change on an item and shows the history on the item page. Along the way you use everything a plugin needs: events, storage, a route, a UI slot and the tests Slate runs before it accepts a plugin.

All code here is complete and tested. You can paste it as is.

## What you need

| Tool | Version | Check with |
| --- | --- | --- |
| Go | 1.22 or newer | `go version` |
| Flutter | 3.29 or newer (Dart 3.7+) | `flutter --version` |
| Docker (optional) | any recent | `docker compose version` |
| make, curl | any | |

Without Docker, use `make sandbox-run` wherever this guide says `make sandbox-up`.

## 1. Look around (2 min)

```
sdk/go/slate-sdk        Go SDK: the Plugin and Host interfaces, events, manifest checks
sdk/go/slate-sdk/sdktest  a tiny in-memory host for unit tests
sdk/flutter/slate_sdk   Flutter SDK: UI slots, plugin registry, PluginApi, SlateTokens
sandbox/mock-core       an in-memory stand-in for Slate (data, permissions, events)
sandbox/staging         the staging API server + Docker setup + seed data
sandbox/contract-tests  the checks Slate runs on every plugin
sandbox/flutter_host    a small Slate-like app that shows your plugin's UI
plugins/time-tracker    a complete sample plugin to copy from
docs/                   the SDK reference (02) and this guide (03)
```

The rule that matters most: **a plugin talks to Slate only through the SDK's `Host`**. It never touches a database or Slate's own code, and it can only do what its `plugin.json` declares.

## 2. Start the sandbox (3 min)

```bash
make sandbox-up                         # or: make sandbox-run (no Docker)
curl -s localhost:8040/api/v1/health    # {"env":"sandbox","status":"ok"}
curl -s localhost:8040/_sandbox/users   # demo users and their tokens
```

The sandbox has fake data: 2 workspaces (`northwind`, `harbor`), 4 people, 3 projects, 42 items in every status and kind, sub-items, comments and 2 sprints. Sign in by sending a token, for example `Authorization: Bearer sandbox-chloe`.

| Token | Person | Role in northwind | Role in harbor |
| --- | --- | --- | --- |
| `sandbox-ava` | Ava Fernhill | owner | owner |
| `sandbox-ben` | Ben Okoro | admin | (not a member) |
| `sandbox-chloe` | Chloe Marsh | member | member |
| `sandbox-dev` | Dev Ranaweera | member | guest |

Try the sample plugin, Time Tracker:

```bash
T="Authorization: Bearer sandbox-chloe"
W=localhost:8040/api/v1/workspaces/northwind
curl -s -X POST -H "$T" $W/plugins/time-tracker/items/BAKE-2/start
curl -s -X PATCH -H "$T" -d '{"status":"done"}' $W/items/BAKE-2   # fires item.status_changed
curl -s -H "$T" $W/plugins/time-tracker/me/running                 # {"running":null}: it stopped itself
make sandbox-seed                                                  # put everything back
```

## 3. Write the plugin (10 min)

Create `plugins/status-log/` with three files.

**`plugins/status-log/plugin.json`**: everything the plugin is allowed to do. Slate refuses anything that is not listed here.

```json
{
  "id": "status-log",
  "name": "Status Log",
  "version": "0.1.0",
  "sdkVersion": "0.1.0",
  "description": "Keeps a history of every status change on an item.",
  "scopes": ["items:read", "storage"],
  "events": ["item.status_changed"],
  "routes": [{ "method": "GET", "path": "/items/{key}/history" }],
  "ui": [{ "slot": "item.side_panel", "id": "history", "label": "Status history" }],
  "settings": []
}
```

**`plugins/status-log/go.mod`**: use your own module path. The `replace` points at the SDK in this repository.

```
module example.com/status-log

go 1.22

require github.com/bertbeck/slate_dev/sdk/go/slate-sdk v0.1.0

replace github.com/bertbeck/slate_dev/sdk/go/slate-sdk => ../../sdk/go/slate-sdk
```

**`plugins/status-log/statuslog.go`**:

```go
// Package statuslog records every status change on an item.
package statuslog

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

//go:embed plugin.json
var manifest []byte

// Change is one recorded status change.
type Change struct {
	From string `json:"from"`
	To   string `json:"to"`
	By   string `json:"by"`
	At   string `json:"at"`
}

// Plugin is the Status Log plugin.
type Plugin struct{ host sdk.Host }

// New returns the plugin.
func New() *Plugin { return &Plugin{} }

func (p *Plugin) ID() string                     { return "status-log" }
func (p *Plugin) Name() string                   { return "Status Log" }
func (p *Plugin) Version() string                { return "0.1.0" }
func (p *Plugin) SDKVersion() string             { return "0.1.0" }
func (p *Plugin) Manifest() []byte               { return manifest }
func (p *Plugin) Shutdown(context.Context) error { return nil }

// Init registers the route and the event handler.
func (p *Plugin) Init(_ context.Context, host sdk.Host) error {
	p.host = host
	if err := host.Routes().Handle(http.MethodGet, "/items/{key}/history", p.history); err != nil {
		return err
	}
	return host.Events().Subscribe(sdk.EventItemStatusChanged, p.onStatusChanged)
}

// onStatusChanged stores one entry per change, keyed so List returns them in order.
func (p *Plugin) onStatusChanged(ctx context.Context, e sdk.Event) error {
	d, err := e.DecodeStatusChanged()
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(Change{From: d.From, To: d.To, By: e.ActorName, At: e.At.Format("2006-01-02 15:04")})
	key := fmt.Sprintf("log:%s:%020d", d.ItemKey, e.At.UnixNano())
	return p.host.Storage().Set(ctx, key, raw)
}

// history returns the item's changes, oldest first.
func (p *Plugin) history(w http.ResponseWriter, r *http.Request) {
	it, err := p.host.Items().Get(r.Context(), r.PathValue("key")) // also checks the caller can see it
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	kvs, err := p.host.Storage().List(r.Context(), "log:"+it.Key+":")
	if err != nil {
		sdk.WriteHostError(w, err)
		return
	}
	out := []Change{}
	for _, kv := range kvs {
		var c Change
		if json.Unmarshal(kv.Value, &c) == nil {
			out = append(out, c)
		}
	}
	sdk.WriteJSON(w, http.StatusOK, map[string]any{"item_key": it.Key, "changes": out})
}
```

Two things to notice:

- **The event handler** gets a `ctx` with no signed-in user: it acts as the plugin, inside the event's workspace. Storage is automatically separate per workspace.
- **The route handler** passes `r.Context()`, so `Items().Get` applies the signed-in person's permissions. Someone who can't see the item gets a 404.

## 4. Unit-test it (3 min)

**`plugins/status-log/statuslog_test.go`**: `sdktest` is an in-memory host that enforces your manifest, so a test fails if you use something you didn't declare.

```go
package statuslog

import (
	"context"
	"encoding/json"
	"testing"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
	"github.com/bertbeck/slate_dev/sdk/go/slate-sdk/sdktest"
)

func TestRecordsStatusChanges(t *testing.T) {
	p := New()
	h, err := sdktest.New(p.Manifest())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Init(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	h.AddItem("ws1", sdk.Item{Key: "A-1", ProjectKey: "A", Status: "todo"})
	h.SetStatus("ws1", "A-1", "doing") // fires item.status_changed
	h.SetStatus("ws1", "A-1", "done")

	me := sdk.Caller{UserID: "u1", WorkspaceID: "ws1", Role: sdk.RoleMember}
	rec := h.Do(me, "GET", "/items/A-1/history", nil)
	var got struct{ Changes []Change }
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || len(got.Changes) != 2 || got.Changes[1].To != "done" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
```

```bash
cd plugins/status-log && go test ./...
```

## 5. Add the UI (5 min)

**`plugins/status-log/flutter/pubspec.yaml`**:

```yaml
name: slate_status_log
version: 0.1.0
publish_to: none

environment:
  sdk: ">=3.7.0 <4.0.0"

dependencies:
  flutter:
    sdk: flutter
  slate_sdk:
    path: ../../../sdk/flutter/slate_sdk
```

**`plugins/status-log/flutter/lib/slate_status_log.dart`**: fills the `item.side_panel` slot declared in `plugin.json`.

```dart
import 'package:flutter/material.dart';
import 'package:slate_sdk/slate_sdk.dart';

/// Entry point Slate uses to register the plugin.
SlatePlugin slatePlugin() => const StatusLogPlugin();

/// Status Log: shows an item's status history in its side panel.
class StatusLogPlugin extends SlatePlugin {
  const StatusLogPlugin();

  @override
  String get id => 'status-log';
  @override
  String get name => 'Status Log';
  @override
  String get version => '0.1.0';
  @override
  String get sdkVersion => '0.1.0';

  @override
  Widget? buildItemSidePanel(BuildContext context, SlateContext host, SlateItemRef item) =>
      _History(key: ValueKey('status-log/${item.key}/${item.status}'), api: host.apiFor(id), itemKey: item.key);
}

class _History extends StatelessWidget {
  const _History({super.key, required this.api, required this.itemKey});
  final PluginApi api;
  final String itemKey;

  @override
  Widget build(BuildContext context) => FutureBuilder<Map<String, dynamic>>(
        future: api.get('/items/$itemKey/history'),
        builder: (context, snap) {
          final changes = (snap.data?['changes'] as List?) ?? const [];
          return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text('Status history', style: SlateTokens.sectionTitle(context)),
            if (snap.hasError) Text('${snap.error}'),
            if (snap.hasData && changes.isEmpty) Text('No changes yet.', style: TextStyle(color: SlateTokens.muted(context))),
            for (final c in changes.reversed)
              if (c is Map) Text('${c['at']}  ${c['from']} → ${c['to']}  (${c['by']})'),
          ]);
        },
      );
}
```

A plugin's Flutter code may depend only on `flutter` and `slate_sdk`. Use `PluginApi` (from `host.apiFor(id)`) for your routes, and `SlateTokens` so you match Slate's look.

**Two naming rules let Slate's build register your plugin automatically:**

- **Go:** the package at the module root exports `New()`.
- **Dart:** the main library `lib/<package>.dart` defines a top-level `SlatePlugin slatePlugin()`.

The contract tests check both.

## 6. Run the contract tests (2 min)

These are the checks Slate runs before accepting a plugin:

- the manifest is valid;
- `Init` works;
- every declared route is registered and answers without server errors, for an owner, a member and a guest;
- events are handled without errors;
- nothing undeclared is used;
- there are no forbidden imports;
- `Shutdown` returns promptly.

**`plugins/status-log/contract/go.mod`**: a separate module, so the plugin itself still depends only on the SDK.

```
module example.com/status-log/contract

go 1.22

require (
	example.com/status-log v0.0.0
	github.com/bertbeck/slate_dev/sandbox/contract-tests v0.1.0
	github.com/bertbeck/slate_dev/sandbox/mock-core v0.1.0
	github.com/bertbeck/slate_dev/sdk/go/slate-sdk v0.1.0
)

replace (
	example.com/status-log => ../
	github.com/bertbeck/slate_dev/sandbox/contract-tests => ../../../sandbox/contract-tests
	github.com/bertbeck/slate_dev/sandbox/mock-core => ../../../sandbox/mock-core
	github.com/bertbeck/slate_dev/sdk/go/slate-sdk => ../../../sdk/go/slate-sdk
)
```

**`plugins/status-log/contract/contract_test.go`**:

```go
package contract_test

import (
	"testing"

	statuslog "example.com/status-log"
	"github.com/bertbeck/slate_dev/sandbox/contract-tests"
	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

func TestContract(t *testing.T) {
	contract.Run(t, func() sdk.Plugin { return statuslog.New() }, contract.Options{SourceDir: "..", FlutterDir: "../flutter"})
}
```

Then run:

```bash
make plugin-test PLUGIN=status-log
```

That runs the boundary check, your unit tests, the contract tests and your Flutter tests.

## 7. See it running (5 min)

**Backend:** compile the plugin into the staging server.

1. In `sandbox/staging/go.mod`, add `example.com/status-log v0.0.0` under `require`, and `example.com/status-log => ../../plugins/status-log` under `replace`.
2. In `sandbox/staging/cmd/staging/plugins.go`, import `statuslog "example.com/status-log"` and add this line to `compiledIn`:

    ```go
    "status-log": func() sdk.Plugin { return statuslog.New() },
    ```

3. Restart the sandbox, change a status and read the history:

    ```bash
    make sandbox-down && make sandbox-up        # or restart make sandbox-run
    curl -s -X PATCH -H "$T" -d '{"status":"review"}' $W/items/BAKE-2
    curl -s -H "$T" $W/plugins/status-log/items/BAKE-2/history
    # {"changes":[{"from":"doing","to":"review","by":"Chloe Marsh","at":"..."}],"item_key":"BAKE-2"}
    ```

**UI:** show it in the sandbox app.

1. In `sandbox/flutter_host/pubspec.yaml`, add:

    ```yaml
    slate_status_log:
      path: ../../plugins/status-log/flutter
    ```

2. In `sandbox/flutter_host/lib/plugins.dart`, import `package:slate_status_log/slate_status_log.dart` as `status_log` and add `..register(status_log.slatePlugin())`.
3. Run the app:

    ```bash
    cd sandbox/flutter_host && flutter pub get && flutter run -d chrome
    ```

4. Sign in as Chloe, open **northwind → Bakery Ops → BAKE-2**, and change the status. The side panel shows the history.

## 8. Handy sandbox tools

| Command | Does |
| --- | --- |
| `make sandbox-seed` | Restores the seed data and clears plugin storage and settings. |
| `curl -X POST localhost:8040/_sandbox/events -d '{"type":"sprint.started","workspace":"northwind"}'` | Fires any event with a sample payload. Add `"data": {...}` to set your own. |
| `curl localhost:8040/_sandbox/calls?plugin=status-log` | Every Host call your plugin made, including refused ones. |
| `PLUGINS=status-log make sandbox-run` | Loads only your plugin. |

## 9. Before you submit

- [ ] `make plugin-test PLUGIN=<your-id>` passes.
- [ ] `plugin.json` lists only what you use. The contract tests flag declared-but-unused events.
- [ ] Your plugin reads core data only through `Host`, and stores its own data only in `Storage`.
- [ ] Your routes return Slate's error shape (`sdk.WriteError` / `sdk.WriteHostError`) and never a 5xx for bad input.
- [ ] Your README says what the plugin adds and lists its routes, events and storage keys (copy `plugins/time-tracker/README.md`).
- [ ] Your signed CLA is on file. Your username must appear in `CLA-SIGNATURES.md`; see `CONTRIBUTING.md`.
- [ ] Open a pull request in this repository that adds `plugins/<your-id>/`. CI runs every check above. The maintainers then test your plugin against the real Slate core and review it before it ships.

## Limits in SDK v0.1

- Data access is read-only: items, projects and members.
- No file storage and no scheduled jobs.
- Plugins are compiled into Slate after review; there is no upload or marketplace yet.

The full API is in `02-sdk-reference.md`.
