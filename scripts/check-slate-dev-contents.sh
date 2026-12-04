#!/usr/bin/env bash
# Builds the Slate_dev repository contents in a temporary folder and proves
# they stand alone: no Slate core source, no imports of it, no paths into it,
# no secrets, and every Go module builds and tests with nothing else present.
# Usage: ./scripts/check-slate-dev-contents.sh [--out DIR]
#   --out DIR  keep the checked package in DIR (the publish workflow syncs it)
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ ! -d backend ]]; then
  echo "This check runs in Slate's private repository, where the package is built from."; exit 0
fi
keep=""
if [[ "${1:-}" == "--out" ]]; then keep="${2:?--out needs a directory}"; fi

# What Slate_dev gets (source path -> path in Slate_dev).
COPY=(
  "sdk:sdk"
  "sandbox:sandbox"
  "plugins/time-tracker:plugins/time-tracker"
  "docs/plugin-sdk/02-sdk-reference.md:docs/02-sdk-reference.md"
  "docs/plugin-sdk/03-sandbox-guide.md:docs/03-sandbox-guide.md"
  "docs/plugin-sdk/04-slate-dev-contents.md:docs/04-slate-dev-contents.md"
  "docs/plugin-sdk/README.slate-dev.md:README.md"
  "slate-dev/.:."
  "plugins.mk:Makefile"
  "scripts/check-plugin-boundaries.sh:scripts/check-plugin-boundaries.sh"
  "scripts/check-slate-dev-contents.sh:scripts/check-slate-dev-contents.sh"
)
# Never copied: backend/, frontend/, docs/plugin-sdk/01-core-vs-plugins.md (core audit), other docs.

out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
fail=0
problem() { echo "FAIL: $*"; fail=1; }

for pair in "${COPY[@]}"; do
  src=${pair%%:*}; dst=${pair#*:}
  if [[ "$src" == */. ]]; then  # overlay: copy the folder's contents (incl. dotfiles) into dst
    mkdir -p "$out/$dst"; cp -R "$src" "$out/$dst"; continue
  fi
  mkdir -p "$out/$(dirname "$dst")"
  cp -R "$src" "$out/$dst"
done
# Build artifacts never travel.
find "$out" \( -name build -o -name .dart_tool -o -name .packages -o -name pubspec.lock -o -name '.flutter-plugins*' \) -prune -exec rm -rf {} + 2>/dev/null || true

echo "== Slate_dev contents"
( cd "$out" && find . -type f | sed 's|^\./||' | sort | awk -F/ '{print "  " $0}' )
echo "  ($(find "$out" -type f | wc -l | tr -d ' ') files)"

echo "== 1. No core source copied"
for d in backend frontend internal; do
  [[ -e "$out/$d" ]] && problem "folder $d/ is present"
done
if grep -rlE '^package (app|items|projects|workspaces|auth|plugins|events)$' --include=*.go "$out" | grep -v '/sandbox/\|/sdk/\|/plugins/' ; then problem "core Go packages found"; fi
[[ -e "$out/docs/01-core-vs-plugins.md" ]] && problem "the internal core audit was copied"

echo "== 2. No imports of core code"
# Real compiled imports (including test imports), per module, from go list.
while IFS= read -r mod; do
  dir=$(dirname "$mod")
  if (cd "$dir" && GOFLAGS=-mod=mod GOPROXY=off go list -e -deps -test -f '{{.ImportPath}}' ./... 2>/dev/null | grep -E '^slate(/|$)'); then
    problem "${dir#"$out"/} depends on module slate"
  fi
done < <(find "$out" -name go.mod)
if grep -rnE "^(import|export) ['\"]package:slate/" --include=*.dart "$out"; then problem "Dart code imports package:slate"; fi
if grep -rnE '^module slate$|^\s*slate v' --include=go.mod "$out"; then problem "a go.mod refers to module slate"; fi

echo "== 3. No paths into the core repository"
# Every replace target and pubspec path must resolve inside the copy.
while IFS= read -r mod; do
  dir=$(dirname "$mod")
  while read -r target; do
    [[ -z "$target" ]] && continue
    resolved=$(cd "$dir" && cd "$target" 2>/dev/null && pwd -P || echo MISSING)
    [[ "$resolved" == "$(cd "$out" && pwd -P)"* ]] || problem "$mod replace -> $target leaves Slate_dev ($resolved)"
  done < <(grep -oE '=> +[^ ]+' "$mod" | sed 's/=> *//')
done < <(find "$out" -name go.mod)
while IFS= read -r pub; do
  dir=$(dirname "$pub")
  while read -r target; do
    resolved=$(cd "$dir" && cd "$target" 2>/dev/null && pwd -P || echo MISSING)
    [[ "$resolved" == "$(cd "$out" && pwd -P)"* ]] || problem "$pub path -> $target leaves Slate_dev ($resolved)"
  done < <(grep -oE '^\s+path: .+' "$pub" | sed 's/.*path: *//')
done < <(find "$out" -name pubspec.yaml)
if grep -rnE '(^|[^a-z_])(backend|frontend)/' "$out" --include=*.go --include=*.dart --include=*.yaml --include=*.yml --include=*.md --include=Makefile --include=Dockerfile | grep -v 'scripts/check-' | grep -v 'docs/04-slate-dev-contents.md'; then
  problem "files refer to backend/ or frontend/ paths"
fi

echo "== 4. No secrets or real data"
if grep -rnE 're_[A-Za-z0-9_]{20,}|BEGIN [A-Z ]*PRIVATE KEY|tenfins\.com|[a-z]+-tenfins' "$out" | grep -v 'scripts/check-slate-dev-contents.sh'; then
  problem "possible secret or real host found"
fi
if grep -rhoE '[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[a-z]+' "$out" --include=*.go --include=*.json | grep -vE '@example\.test$' | sort -u | grep .; then
  problem "email addresses outside @example.test in data or code"
fi

echo "== 5. Go modules build and test on their own"
while IFS= read -r mod; do
  dir=$(dirname "$mod")
  rel=${dir#"$out"/}
  if (cd "$dir" && GOFLAGS=-mod=mod GOPROXY=off go vet ./... >/dev/null 2>&1 && GOFLAGS=-mod=mod GOPROXY=off go test ./... >/dev/null 2>&1); then
    echo "  ok   $rel"
  else
    problem "$rel does not build/test in isolation"
    (cd "$dir" && GOFLAGS=-mod=mod GOPROXY=off go test ./... 2>&1 | tail -5) || true
  fi
done < <(find "$out" -name go.mod | sort)

echo "== 6. Boundary check inside the copy"
(cd "$out" && ./scripts/check-plugin-boundaries.sh) || problem "boundary check failed in the copy"

if [[ $fail -ne 0 ]]; then echo "Slate_dev contents check FAILED"; exit 1; fi
if [[ -n "$keep" ]]; then
  rm -rf "$keep"; mkdir -p "$(dirname "$keep")"; cp -R "$out" "$keep"
  echo "Package kept in $keep"
fi
echo "Slate_dev contents check passed"
