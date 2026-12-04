# Slate_dev: build plugins for Slate

Everything you need to build and test a Slate plugin without Slate's source code:

| Folder | What it is |
| --- | --- |
| `sdk/` | The Go and Flutter SDKs. |
| `sandbox/` | A mock Slate (`mock-core`), a staging API with fake data (`staging`), the contract tests Slate runs on plugins (`contract-tests`) and a small app that shows plugin UI (`flutter_host`). |
| `plugins/time-tracker/` | A complete sample plugin. |
| `docs/` | The SDK reference and a step-by-step guide. |

Start with **`docs/03-sandbox-guide.md`**: it takes about 30 minutes to build and test your first plugin.

```bash
make sandbox-up                        # staging API on http://localhost:8040 (or: make sandbox-run)
make plugin-test PLUGIN=time-tracker   # what Slate checks before accepting a plugin
```

Report bugs and ask for features in the public Slate repository.
