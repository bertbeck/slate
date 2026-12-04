# Trial with one trusted contributor (step 6)

**Private.** The goal is to find out, with low risk, whether outside developers can ship useful Slate features through the plugin SDK. The outcome decides whether to roll the programme out, and whether to go source-available.

## Before day 1

- [ ] Pick the contributor: a Go and Flutter developer we already trust, ideally someone who has used Slate.
- [ ] They sign the NDA (`docs/legal/NDA-draft.md`, once a lawyer has finalised it) and the CLA (`slate_dev/CLA.md`). Add them to `CLA-SIGNATURES.md`.
- [ ] Invite them to `bertbeck/slate_dev` with **Write** access. Branch protection keeps `main` safe, and they never get access to `bertbeck/slate`.
- [ ] Create the first issue in slate_dev from the task below.
- [ ] Agree a weekly 30-minute check-in and a shared channel for questions.

## First task: Calendar view plugin

Paste this as an issue in slate_dev:

> **Calendar view plugin (`calendar-view`)**
>
> Add a sidebar page that shows the workspace's open items on a month calendar, by due date.
>
> - **Slot:** `sidebar.nav` ("Calendar"). Optionally `project.tab` for one project.
> - **Backend route:** `GET /month?year=2026&month=12`. It returns items with a `due_date` in that month that the caller can see: key, title, status, project and assignee. Use `Items().List` per project, or one call with a high limit, and filter by `due_date`.
> - **Settings:** `week_starts_on`: `monday` or `sunday` (string, default `monday`).
> - **Scopes:** `items:read`, `projects:read`, `settings:read`. No events and no storage are needed.
> - **Done when:**
>     - `make plugin-test PLUGIN=calendar-view` passes;
>     - the page works in `sandbox/flutter_host` against the seed data (northwind has due dates in November and December 2026);
>     - the README lists the route and the setting.

This is a deliberately small, read-only task. It exercises routes, a UI slot and settings, and leaves no data behind.

## Timeline (3 weeks)

| Week | Contributor | Us |
| --- | --- | --- |
| 1 | Reads the guide, builds the Status Log example from `03-sandbox-guide.md`, opens a proposal issue | Answer questions and note every doc gap |
| 2 | Builds the Calendar plugin and opens a pull request | Run Plugin compatibility on the PR and review the code |
| 3 | Fixes review findings | Merge, compile into staging with `PLUGINS=calendar-view`, try it with real users |

## What we measure

| Question | Measure | Target |
| --- | --- | --- |
| Is the kit usable on its own? | Time from invite to the first passing `make plugin-test` | Under half a day |
| Are the docs enough? | Questions only the core team could answer | Fewer than 5 |
| Does the boundary hold? | SDK changes or core access needed to finish the task | None, or small SDK additions only |
| Is the quality acceptable? | Review rounds before merge; contract or compat failures after merge | 2 rounds or fewer; 0 failures |
| Is it worth it? | Core-team hours spent supporting vs. the feature delivered | Supporting takes less time than building it ourselves |

## The decision at the end

### Roll out?

- **Yes, if** the targets are mostly met. Then: invite 3–5 more contributors, publish slate_dev, and add a plugin proposals board.
- **Not yet, if** the boundary leaked (the core had to change for the plugin) or the docs needed heavy hand-holding. Fix those first, then run one more trial.

### Go source-available?

Hold this decision until there are several contributors. Three options:

| Option | Contributors see | We keep | Trade-off |
| --- | --- | --- | --- |
| Stay as now | SDK + sandbox (Apache 2.0) | All core code private | Simplest. Contributors are limited to what the SDK exposes. |
| Source-available core | Core code readable, under a license that forbids running a competing service | The commercial right to host Slate | Contributors can propose core fixes. Needs a carefully chosen license and lawyer review. |
| Open core | Some core modules open source, the rest private | The private modules | More community. A harder line to maintain. |

The plugin route only proves itself with real contributors, so this trial is the evidence for the choice.
