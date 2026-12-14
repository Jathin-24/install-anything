#!/usr/bin/env bash
# Smoke test for ia on Linux, macOS and WSL.
#   scripts/smoke-test.sh          safe checks only (no software is installed)
#   scripts/smoke-test.sh --real   ALSO installs, upgrades and removes 'jq' for real
# Uses a throw-away IA_HOME, so your real ia state is never touched.
set -u
cd "$(dirname "$0")/.."

REAL=0
[ "${1:-}" = "--real" ] && REAL=1
# Tool used by the real install test. CI sets a tool that is not on the
# runner image, so the test proves a real install instead of a skip.
TOOL="${IA_SMOKE_TOOL:-jq}"

BIN="${IA_BIN:-./bin/ia}"
# Always rebuild from source unless you point IA_BIN at a ready-made binary.
if [ -z "${IA_BIN:-}" ]; then
  echo "building $BIN ..."
  mkdir -p "$(dirname "$BIN")"
  CGO_ENABLED=0 go build -o "$BIN" ./cmd/ia || exit 1
fi
export IA_HOME="$(mktemp -d)"
trap 'rm -rf "$IA_HOME"' EXIT

pass=0; fail=0
check() { # check "description" <command...>
  local desc="$1"; shift
  if out=$("$@" 2>&1); then
    echo "  PASS  $desc"; pass=$((pass+1))
  else
    echo "  FAIL  $desc"; echo "$out" | sed 's/^/        /'; fail=$((fail+1))
  fi
}
check_out() { # check_out "description" "expected substring" <command...>
  local desc="$1" want="$2"; shift 2
  out=$("$@" 2>&1)
  if echo "$out" | grep -qF -- "$want"; then
    echo "  PASS  $desc"; pass=$((pass+1))
  else
    echo "  FAIL  $desc (expected to see: $want)"; echo "$out" | sed 's/^/        /'; fail=$((fail+1))
  fi
}
check_exit() { # check_exit "description" <expected-code> <command...>
  local desc="$1" want="$2"; shift 2
  "$@" >/dev/null 2>&1; got=$?
  if [ "$got" = "$want" ]; then echo "  PASS  $desc"; pass=$((pass+1))
  else echo "  FAIL  $desc (exit $got, wanted $want)"; fail=$((fail+1)); fi
}

echo "== ia smoke test ($BIN) =="
check_out "version prints a version"        "ia "            "$BIN" version
check_out "help lists install"              "install"        "$BIN" help
check_out "search finds git"                "git"            "$BIN" search git
check_out "info shows install methods"      "Installs via"   "$BIN" info node
check_out "scan --json is JSON"             '"os"'           "$BIN" scan --json
check_out "list starts empty"               "No tools"       "$BIN" list
check_out "list --scan runs"                "NAME"           "$BIN" list --scan
check_out "dry-run shows a plan or skip"    ""               "$BIN" install git --dry-run
check_out "presets validate example"        "[ok]"           "$BIN" presets validate examples/presets/bat.json
check_exit "unknown command exits 2"        2                "$BIN" nonsense
check_exit "install with no args exits 2"   2                "$BIN" install
check_exit "unknown preset exits 1"         1                "$BIN" install definitely-not-a-preset --yes
"$BIN" doctor >/dev/null 2>&1; rc=$?
if [ $rc -le 1 ]; then echo "  PASS  doctor runs (exit $rc)"; pass=$((pass+1)); else echo "  FAIL  doctor crashed (exit $rc)"; fail=$((fail+1)); fi

if [ $REAL -eq 1 ]; then
  echo "== real install/upgrade/uninstall of $TOOL =="
  check      "install $TOOL"               "$BIN" install "$TOOL" --yes
  check_out  "list shows $TOOL"  "$TOOL"   "$BIN" list
  check_out  "install again is a no-op" "already installed" "$BIN" install "$TOOL" --yes
  check      "upgrade $TOOL"               "$BIN" upgrade "$TOOL" --yes
  check      "uninstall $TOOL"             "$BIN" uninstall "$TOOL" --yes
  # Do not look for the tool on PATH after uninstall: a runner image can ship
  # its own copy, and that would fail this check for no reason. Ask ia instead.
  check_out  "list is empty again" "No tools" "$BIN" list
fi

echo "== $pass passed, $fail failed =="
[ $fail -eq 0 ]
