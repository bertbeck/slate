# Repositories and CI (step 4)

**Private: this file stays in `bertbeck/slate` and is not published to slate_dev.**

## The repositories

| Repo | Visibility | Holds | Who writes to it |
| --- | --- | --- | --- |
| `bertbeck/slate` | Private | Everything: core, SDK, sandbox, sample plugin, all docs. **The source of truth.** | The core team |
| `bertbeck/slate_dev` | Private for the trial; can go public later (it holds no core code) | The developer kit, published automatically from `slate`, plus contributor plugins in `plugins/<id>/` | The publish workflow (owned paths); contributors (their plugin folder, through pull requests) |
| Public `slate` (later) | Public | README, screenshots, docs, issue tracker, releases. No source. | The core team |

## The workflows

| Repo | Workflow | Runs when | Does |
| --- | --- | --- | --- |
| slate | `quality.yml` | Every pull request; manual | Backend: gofmt, vet, all tests on Postgres, including **every compiled-in plugin against the real core**. Plugin SDK and sandbox tests. Slate_dev package check. Flutter analyze, test and web build for the SDK, plugin, sandbox app and frontend. |
| slate | `plugin-compat.yml` | Manual (any slate_dev branch or PR); weekly | Checks out slate_dev and links every contributor plugin into the core build (`scripts/link-plugin.sh`). Then runs each plugin's own tests, the real-core contract test and a frontend web build with the plugins compiled in. |
| slate | `publish-slate-dev.yml` | Push to `main` that touches the kit; manual | Builds and checks the package (`check-slate-dev-contents.sh`), then syncs it into slate_dev. Contributor plugins and `CLA-SIGNATURES.md` are left alone. |
| slate | `deploy.yml` (existing) | Push to `main` | Unchanged. Plugins stay off in production until `PLUGINS` is set on the server. |
| slate_dev | `ci.yml` | Every pull request; push to `main` | Boundary check, gofmt, vet and tests for every Go module (including contract tests). Flutter analyze and tests, plus a sandbox web build. Docker build and smoke test of the staging API. **CLA check** (the PR author must be listed in `CLA-SIGNATURES.md` on the base branch). |

## One-time setup (repo admin)

### 1. Deploy key, so `slate` can read and publish to `slate_dev`

```bash
ssh-keygen -t ed25519 -C slate-publisher -f slate_dev_deploy -N ""
```

1. In **slate_dev → Settings → Deploy keys → Add deploy key**, paste the contents of `slate_dev_deploy.pub`. Name it "slate publisher" and tick **Allow write access**.
2. In **slate → Settings → Secrets and variables → Actions → New repository secret**, add `SLATE_DEV_DEPLOY_KEY` with the full contents of `slate_dev_deploy`, including the BEGIN and END lines.
3. Delete both local key files.

Without the secret:

- `publish-slate-dev.yml` warns and publishes nothing.
- `plugin-compat.yml` can only read slate_dev if it is public.

### 2. Branch protection

- **slate_dev, `main`:**
    - require a pull request;
    - require the status checks "Go - boundary, unit and contract tests", "Flutter - analyze and test", "Sandbox Docker image builds and serves" and "CLA signed";
    - require review from code owners;
    - use a ruleset rather than classic branch protection, and add **Deploy keys** as a bypass actor, so the publish workflow can push.
- **slate, `main`:** require the three `quality.yml` checks before merging.

### 3. Actions settings

In both repos, check that **Settings → Actions → General** allows actions from GitHub and verified creators. The workflows use `actions/checkout`, `actions/setup-go` and `subosito/flutter-action`.

## How a contributor's plugin reaches Slate

1. The contributor signs the CLA. A maintainer adds them to `CLA-SIGNATURES.md` in slate_dev.
2. They open a pull request in slate_dev that adds `plugins/<id>/`, and `ci.yml` must pass. That job runs their code inside slate_dev only, with no access to the core.
3. **A maintainer reads the plugin's code.** This happens before step 4, because step 4 runs their code next to the core source.
4. The maintainer runs **slate → Actions → Plugin compatibility → Run workflow** with `slate_dev_ref` set to `refs/pull/<N>/head`. This tests the plugin against the real core.
5. If it passes, the maintainer approves and merges in slate_dev.
6. To ship it, a maintainer copies `plugins/<id>/` into `slate`, runs `scripts/link-plugin.sh plugins/<id>` and opens a pull request in `slate`. `quality.yml` runs the real-core contract test on it.
7. After the merge, set `PLUGINS=<id>` on the staging server first, then production.

**Security rule:** never run Plugin compatibility on code you haven't read. The workflow leaves no credentials on disk, but the core source is in the same workspace, and contributor tests could send it out. Compiled-in plugins also run inside Slate in production, so code review is the safety gate (see the v0.1 limits in the SDK reference).

## Linking a plugin by hand

```bash
scripts/link-plugin.sh path/to/plugin        # edits backend/go.mod, available.go, frontend pubspec + plugins.dart
cd backend && TEST_DATABASE_URL=... go test -run TestPluginContractsAgainstRealCore -v ./internal/app
```

The script only edits between the `plugin-imports` / `plugin-registry` markers and can be run more than once safely.

## Cost (GitHub Actions minutes)

These are estimates; check the real durations after the first runs.

| Run | About |
| --- | --- |
| slate Quality, per pull request | 10–15 minutes across 3 parallel jobs (the Flutter web build is the slowest) |
| slate_dev CI, per pull request | 8–12 minutes |
| Plugin compatibility | 10 minutes per run (weekly, plus manual runs) |

When the self-hosted runner is ready, switch the `runs-on:` of the heavy jobs to it.
