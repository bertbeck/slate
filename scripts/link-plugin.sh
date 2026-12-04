#!/usr/bin/env bash
# Links a plugin folder into this Slate build (backend + frontend) so it can be
# tested against the real core. CI uses it for plugins from slate_dev.
#
#   scripts/link-plugin.sh <plugin-dir>      e.g. _slate_dev/plugins/status-log
#
# Conventions every plugin follows (see the SDK reference):
#   Go:   the module root is the plugin package and exports New() (an sdk.Plugin).
#   Dart: <plugin-dir>/flutter is a package whose main library
#         lib/<package>.dart exports a top-level slatePlugin().
# The script is idempotent and only edits between the plugin-* markers.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
dir="$(cd "$1" && pwd)"
python3 - "$root" "$dir" <<'PY'
import json, os, re, subprocess, sys
root, plug = sys.argv[1], sys.argv[2]

def die(msg):
    sys.exit("link-plugin: " + msg)

manifest = json.load(open(os.path.join(plug, "plugin.json")))
pid = manifest["id"]
if not re.fullmatch(r"[a-z][a-z0-9-]{1,39}", pid):
    die(f"bad plugin id {pid!r}")
alias = "plugin_" + pid.replace("-", "_")

def insert(path, marker, line):
    src = open(path).read()
    begin, end = f"{marker}:begin", f"{marker}:end"
    if begin not in src or end not in src:
        die(f"{path} has no {marker} markers")
    head, rest = src.split(begin, 1)
    block, tail = rest.split(end, 1)
    squash = lambda t: re.sub(r"\s+", " ", t)
    if squash(line.strip()) in squash(block):  # gofmt may realign spacing
        return False
    # insert just above the end-marker line, with the same indentation
    last = block.rsplit("\n", 1)[-1]
    indent = re.match(r"[ \t]*", last).group(0)
    block = block[: len(block) - len(last)] + indent + line.strip() + "\n" + last
    open(path, "w").write(head + begin + block + end + tail)
    return True

# --- Go ---
gomod = open(os.path.join(plug, "go.mod")).read()
m = re.search(r"^module\s+(\S+)", gomod, re.M)
if not m:
    die("plugin go.mod has no module line")
module = m.group(1)
backend = os.path.join(root, "backend")
rel = os.path.relpath(plug, backend)
subprocess.run(["go", "mod", "edit", f"-require={module}@v0.0.0", f"-replace={module}={rel}"], cwd=backend, check=True)
available = os.path.join(backend, "internal", "plugins", "available.go")
insert(available, "plugin-imports", f'{alias} "{module}"')
insert(available, "plugin-registry", f'"{pid}": func() sdk.Plugin {{ return {alias}.New() }},')
subprocess.run(["gofmt", "-w", available], check=True)
print(f"linked Go module {module} as {pid}")

# --- Flutter (optional) ---
fl = os.path.join(plug, "flutter")
pub = os.path.join(fl, "pubspec.yaml")
if os.path.exists(pub):
    name = re.search(r"^name:\s*(\S+)", open(pub).read(), re.M).group(1)
    lib = os.path.join(fl, "lib", f"{name}.dart")
    if not os.path.exists(lib):
        die(f"{lib} not found (the main library must be lib/{name}.dart)")
    front = os.path.join(root, "frontend")
    frel = os.path.relpath(fl, front)
    pubspec = os.path.join(front, "pubspec.yaml")
    text = open(pubspec).read()
    if f"\n  {name}:" not in text:
        text = text.replace("\ndev_dependencies:", f"\n  {name}:\n    path: {frel}\n\ndev_dependencies:", 1)
    # One slate_sdk for everyone: the core's copy wins over the plugin's own path.
    if "dependency_overrides:" not in text:
        text = text.rstrip("\n") + "\n\ndependency_overrides:\n  slate_sdk:\n    path: ../sdk/flutter/slate_sdk\n"
    open(pubspec, "w").write(text)
    reg = os.path.join(front, "lib", "core", "plugins.dart")
    insert(reg, "plugin-imports", f"import 'package:{name}/{name}.dart' as {alias};")
    insert(reg, "plugin-registry", f"..register({alias}.slatePlugin())")
    print(f"linked Flutter package {name}")
PY
