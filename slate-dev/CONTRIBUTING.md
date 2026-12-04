# Contributing to Slate

Thank you for helping build Slate. You can add features to Slate as **plugins**, without access to Slate's core source code.

## Before your first pull request

1. **Sign the CLA.** Read [CLA.md](CLA.md) and send a signed copy to the maintainers (the address is in your invitation). We add your GitHub username to [CLA-SIGNATURES.md](CLA-SIGNATURES.md). Pull requests from unlisted authors fail the CLA check.
2. **Open an issue first** using the "Plugin proposal" template, so we can agree on scope before you build.
3. **Read the guide**, [docs/03-sandbox-guide.md](docs/03-sandbox-guide.md). It walks you through building and testing a plugin in about 30 minutes.

## Building a plugin

- Put your plugin in `plugins/<your-plugin-id>/`. The Go module goes at the root, the Flutter package in `flutter/` and the contract test in `contract/`. Copy `plugins/time-tracker` as a starting point.
- **Go:** the plugin package exports `New()`, returning a `slatesdk.Plugin`.
- **Dart:** the main library, `flutter/lib/<package>.dart`, exports a top-level `slatePlugin()`.
- Declare everything you use in `plugin.json`. Slate refuses anything undeclared.
- Use only the Go standard library and the Slate SDK in Go code; use only `flutter` and `slate_sdk` in Dart.

## Checks your pull request must pass

```bash
make plugin-test PLUGIN=<your-plugin-id>
```

CI runs the same checks on every pull request:

- the boundary check;
- your unit tests;
- the contract tests;
- your Flutter analyze and tests;
- the CLA check.

After review, the maintainers also test your plugin against the real Slate core before it is compiled into Slate.

## What not to change

`sdk/`, `sandbox/`, `docs/`, `plugins/time-tracker/`, `Makefile`, `scripts/` and `.github/` are published from Slate's private repository and overwritten on every release. Open an issue if something there needs changing.

## Licensing

This repository is licensed under Apache 2.0 (see [LICENSE](LICENSE)). Under the CLA, your contributions may also ship inside Slate's proprietary product.
