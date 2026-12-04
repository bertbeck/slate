#!/usr/bin/env bash
# Fails if the plugin SDK or any plugin reaches into Slate's core code.
#   Go:   the SDK may import only the standard library; plugins only stdlib + the SDK.
#   Dart: SDK and plugin packages may not import package:slate/ or relative paths
#         outside their own package, and may depend only on flutter + slate_sdk.
set -euo pipefail
cd "$(dirname "$0")/.."
fail=0
SDK_MOD=github.com/bertbeck/slate_dev/sdk/go/slate-sdk

check_go() { # dir allowed_prefix...
  local dir=$1; shift
  local own listing
  own=$(cd "$dir" && go list -m)
  # -e lists packages even when imports cannot be resolved (a core import usually cannot).
  if ! listing=$(cd "$dir" && GOFLAGS=-mod=mod GOPROXY=off go list -e -f '{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./... 2>&1); then
    echo "BOUNDARY: cannot list packages in $dir:"; echo "$listing" | head -5; fail=1; return
  fi
  while read -r pkg imports; do
    for imp in $imports; do
      case "$imp" in
        "$own"|"$own"/*) continue ;;
      esac
      ok=0
      for allow in "$@"; do
        [[ "$allow" == "*" ]] && ok=1   # anything except Slate core (checked below)
        case "$imp" in "$allow"|"$allow"/*) ok=1 ;; esac
      done
      if [[ "$imp" == slate || "$imp" == slate/* ]]; then
        echo "BOUNDARY: $pkg imports Slate core package $imp"; fail=1; continue
      fi
      first=${imp%%/*}
      if [[ $ok -eq 0 && ( "$first" == *.* || "$imp" == slate || "$imp" == slate/* ) ]]; then
        echo "BOUNDARY: $pkg imports $imp"; fail=1
      fi
    done
  done <<< "$listing"
}

DEV=github.com/bertbeck/slate_dev
check_go sdk/go/slate-sdk
for d in plugins/*/; do
  [[ -f "$d/go.mod" ]] && check_go "$d" "$SDK_MOD"
  # A plugin's contract test imports the plugin itself, whatever its module path.
  [[ -f "$d/contract/go.mod" ]] && check_go "$d/contract" "*"
done
# The sandbox may use the SDK and the other sandbox modules - never Slate core.
# The staging server also compiles in plugins, whatever their module paths.
for d in sandbox/mock-core sandbox/contract-tests; do
  [[ -f "$d/go.mod" ]] && check_go "$d" "$DEV"
done
[[ -f sandbox/staging/go.mod ]] && check_go sandbox/staging "*"

check_dart() { # package dir [extra allowed deps...]
  local dir=$1; shift
  local extra=" $* "
  if grep -rnE "import ['\"]package:slate/|import ['\"](\.\./){3,}" "$dir/lib" "$dir/test" 2>/dev/null; then
    echo "BOUNDARY: $dir imports Slate app code"; fail=1
  fi
  # dependencies: block may list only flutter and slate_sdk
  deps=$(awk '/^dependencies:/{f=1;next} /^[^ ]/{f=0} f && /^  [a-z_]+:/{sub(":","",$1); print $1}' "$dir/pubspec.yaml")
  for dep in $deps; do
    case "$dep" in
      flutter|slate_sdk) ;;
      *) if [[ "$extra" != *" $dep "* ]]; then echo "BOUNDARY: $dir depends on $dep (allowed: flutter, slate_sdk$extra)"; fail=1; fi ;;
    esac
  done
}

check_dart sdk/flutter/slate_sdk
for d in plugins/*/flutter; do
  [[ -f "$d/pubspec.yaml" ]] && check_dart "$d"
done
# The sandbox app may also use package:http and the sample plugin.
[[ -f sandbox/flutter_host/pubspec.yaml ]] && check_dart sandbox/flutter_host http slate_time_tracker

if [[ $fail -ne 0 ]]; then
  echo "Plugin boundary check FAILED"; exit 1
fi
echo "Plugin boundary check passed"
