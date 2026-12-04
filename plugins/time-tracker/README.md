# Time Tracker (sample Slate plugin)

Start and stop a timer on any item. Finished timers become time entries. A running timer stops by itself when its item moves to **Done**.

Members see and stop only their own timers and totals; workspace admins see everyone's.

It uses only the Slate SDK (`sdk/go/slate-sdk` and `sdk/flutter/slate_sdk`), nothing from Slate's core.

## What it adds

| Where | What |
| --- | --- |
| Item page, side panel | A "Time" section: your time on the item, the item total, a Start/Stop button. Admins also see time per person. |
| Project tabs | A "Time" tab: totals per person and per item. Members see their own time; admins see everyone's. |
| Workspace settings | "Cap a single time entry at (hours)", default 12, so a forgotten timer doesn't log days. |

## Backend routes

All routes live under `/api/v1/workspaces/{ws}/plugins/time-tracker`:

| Method and path | Does |
| --- | --- |
| `POST /items/{key}/start` | Starts your timer on the item, stopping any other timer you have running. Guests can't. |
| `POST /items/{key}/stop` | Stops your timer on the item and returns the entry. |
| `GET /items/{key}` | `total_seconds`, `my_seconds`, your `running` timer; `by_member` for admins. |
| `GET /projects/{key}/totals` | `total_seconds`, `by_member`, `by_item`; `scope` is `mine` or `everyone`. |
| `GET /me/running` | Your running timer, or `null`. |

## Events

It subscribes to `item.status_changed`. When `to` is `done`, it stops every running timer on that item (`stopped_by: "auto"`).

## Storage layout (plugin key-value storage, per workspace)

| Key | Value |
| --- | --- |
| `run:{userId}` | The person's running timer. |
| `runidx:{itemKey}:{userId}` | An index so auto-stop can find timers by item. |
| `entry:{projectKey}:{itemKey}:{userId}:{startNanos}` | One finished entry. |

Keys use `:` separators, so the prefix for `BAG-1` never matches `BAG-10`.

## Run the tests

```bash
make plugin-test PLUGIN=time-tracker     # Go + Flutter unit tests, plus the boundary check
```

## Try it in Slate

Start the backend with `PLUGINS=time-tracker`. Without that variable, the plugin is compiled in but stays invisible and its routes return 404.
