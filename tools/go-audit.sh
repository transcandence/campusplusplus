#!/usr/bin/env bash
# tools/go-audit.sh - audit every Go module in the workspace for
# deprecated, unused/dead and vulnerable code.
#
# Usage: tools/go-audit.sh [--strict] [--verbose] [output-file]
#   (default)    report findings; exit non-zero only on vulnerabilities and
#                go.mod/go.sum drift
#   --strict     also exit non-zero on deprecated APIs and dead code
#   --verbose    list every deprecated module in the module graph, not just a count
#   output-file  default /tmp/go-audit.txt
#
# Read-only: this script never edits go.mod. Version pins are not maintained
# by hand here, because a stale list silently *downgrades* modules.
#
# Toolchain: if flake.nix is present the script re-executes itself inside
# `nix develop`, so it cannot be poisoned by a stale GOTOOLCHAIN inherited
# from a long-lived shell (e.g. a tmux server started days ago). Overrides:
#   GO_AUDIT_NO_NIX=1   audit with the current shell instead
#
# Exit codes: 0 clean, 1 findings, 2 setup/toolchain problem.
set -euo pipefail

STRICT=0
VERBOSE=0
OUT=/tmp/go-audit.txt
for a in "$@"; do
  case "$a" in
    --strict)  STRICT=1 ;;
    --verbose) VERBOSE=1 ;;
    -h|--help) sed -n '2,18p' "$0"; exit 0 ;;
    *)         OUT=$a ;;
  esac
done

cd "$(git rev-parse --show-toplevel 2>/dev/null)" \
  || { echo "FATAL: not inside a git repository" >&2; exit 2; }
ROOT=$PWD

# ---------------------------------------------------------------------------
# Re-exec inside the flake dev shell so the Go toolchain and the audit tools
# always match the workspace.
# ---------------------------------------------------------------------------
if [ -z "${GO_AUDIT_IN_SHELL:-}" ] && [ -z "${GO_AUDIT_NO_NIX:-}" ] \
   && [ -f "$ROOT/flake.nix" ] && command -v nix >/dev/null 2>&1; then
  exec nix develop "$ROOT" --command \
    env GO_AUDIT_IN_SHELL=1 bash "$ROOT/tools/go-audit.sh" "$@"
fi

die() { echo "FATAL: $*" >&2; exit 2; }
section() { printf '\n######## %s\n' "$*"; }

# ---------------------------------------------------------------------------
# Preflight. A partially-run audit that still prints "Done" is worse than no
# audit, so every unmet prerequisite is fatal.
# ---------------------------------------------------------------------------
command -v go >/dev/null 2>&1 || die "go not found on PATH"
HAVE_GO=$(go env GOVERSION 2>/dev/null | sed 's/^go//' || true)
NEED_GO=$(sed -n 's/^go \([0-9][0-9.]*\)$/\1/p' go.work 2>/dev/null | head -1 || true)

if [ -n "$NEED_GO" ] && \
   [ "$(printf '%s\n%s\n' "$NEED_GO" "$HAVE_GO" | sort -V | head -1)" != "$NEED_GO" ]; then
  die "go.work requires go >= $NEED_GO, running $HAVE_GO (GOTOOLCHAIN=${GOTOOLCHAIN:-unset})
     Run inside the dev shell, or drop GO_AUDIT_NO_NIX."
fi

# staticcheck is cached per Go version: a binary built by an older toolchain
# silently under-reports newer language constructs.
TOOLS="${XDG_CACHE_HOME:-$HOME/.cache}/go-audit/bin/$HAVE_GO"
mkdir -p "$TOOLS"
if [ ! -x "$TOOLS/staticcheck" ]; then
  ( cd "$TOOLS" && GOTOOLCHAIN=local GOBIN="$TOOLS" \
      go install honnef.co/go/tools/cmd/staticcheck@v0.6.1 ) \
    || die "could not build staticcheck (needs network once; cache: $TOOLS)"
fi
export PATH="$TOOLS:$PATH"

for t in staticcheck deadcode govulncheck; do
  command -v "$t" >/dev/null 2>&1 \
    || die "$t not found on PATH (nix shell nixpkgs#go-tools nixpkgs#gotools nixpkgs#govulncheck)"
done

mapfile -t DIRS < <(go list -m -f '{{.Dir}}' 2>/dev/null || true)
[ "${#DIRS[@]}" -gt 0 ] || die "go list -m returned no modules (broken go.work?)"

PLATFORM=platform/go
HARD=0   # vulnerabilities + go.mod drift
SOFT=0   # deprecated APIs + dead code

count_lines() { local n; n=$(printf '%s\n' "$1" | grep -c . || true); echo "${n:-0}"; }

# ---------------------------------------------------------------------------
# staticcheck, minus generated files. Regenerated handlers trip SA1019 on
# runtime.BindQueryParameter; that is real but only fixable by regenerating,
# so it is counted and summarised rather than printed line by line.
# ---------------------------------------------------------------------------
run_staticcheck() {
  local out line file skipped=0 gen=()
  mapfile -t gen < <(grep -rl --include='*.go' \
      -E '^// Code generated .* DO NOT EDIT\.$' . 2>/dev/null | sed 's|^\./||' | sort || true)
  out=$(staticcheck -checks SA1019,U1000 ./... 2>&1 || true)

  while IFS= read -r line; do
    [ -n "$line" ] || continue
    file=${line%%:*}
    if [ "${#gen[@]}" -gt 0 ] && printf '%s\n' "${gen[@]}" | grep -qxF -- "$file"; then
      skipped=$((skipped+1))
      continue
    fi
    printf '%s\n' "$line"
  done <<< "$out"

  local reported
  reported=$(( $(count_lines "$out") - skipped ))
  if [ "$reported" -gt 0 ]; then
    SOFT=$((SOFT + reported))
  fi
  if [ "$skipped" -gt 0 ]; then
    echo "   ($skipped finding(s) in generated files, suppressed - regenerate to fix)"
  fi
  return 0
}

audit_module() {
  local d=$1 rel=${1#"$ROOT"/}

  pushd "$d" >/dev/null
  section "$rel"

  echo "-- staticcheck (deprecated APIs SA1019, unused code U1000)"
  run_staticcheck

  echo "-- go mod tidy -diff (unused/missing requirements)"
  local tidy
  tidy=$(go mod tidy -diff 2>&1 || true)
  if [ -n "$tidy" ]; then
    printf '%s\n' "$tidy"
    echo "   ^ go.mod/go.sum out of sync"
    HARD=$((HARD+1))
  fi

  if [ "$rel" = "$PLATFORM" ]; then
    echo "-- deadcode: skipped here, see the platform section below"
  else
    echo "-- deadcode (unreachable functions)"
    local dc
    dc=$(deadcode -test ./... 2>&1 || true)
    if [ -n "$dc" ]; then
      printf '%s\n' "$dc"
      SOFT=$((SOFT + $(count_lines "$dc")))
    fi
  fi

  if [ "${#DEPR[@]}" -gt 0 ]; then
    echo "-- deprecated modules this module actually imports (and why)"
    # go mod why prints "# module" headers for every deprecated module, then
    # either a package path list or "(main module does not need module ...)".
    # Blocks are buffered and flushed only when they carry real paths: printing
    # on the fly emits a bare header for every deprecation in the shared module
    # graph, most of which come from golang-migrate's cloud drivers and are
    # never imported.
    go mod why -m "${DEPR[@]}" 2>&1 | awk '
      function flush() {
        if (hdr != "" && body != "") { print hdr; printf "%s", body }
        hdr = ""; body = ""
      }
      /^# /            { flush(); hdr = $0; next }
      /does not need/  { hdr = ""; body = ""; next }
      /^[ \t]*$/       { next }
      { body = body "   " $0 ORS }
      END              { flush() }' || true
  fi

  echo "-- govulncheck (summary)"
  local gv
  gv=$(govulncheck ./... 2>&1 || true)
  printf '%s\n' "$gv" \
    | grep -E '^(Vulnerability #|Your code|No vulnerabilities)|^ +(Found|Fixed) in:' || true
  if ! printf '%s\n' "$gv" | grep -q 'No vulnerabilities found'; then
    HARD=$((HARD+1))
  fi

  popd >/dev/null
}

main() {
  section "Toolchain"
  go version
  grep -H '^go ' go.work || true
  for d in "${DIRS[@]}"; do grep -H '^go ' "$d/go.mod" || true; done

  section "Deprecated modules (whole workspace)"
  mapfile -t DEPR < <(go list -m -u -f '{{if .Deprecated}}{{.Path}}{{end}}' all 2>/dev/null | grep . || true)
  echo "${#DEPR[@]} deprecated module(s) in the workspace module graph."
  if [ "$VERBOSE" = 1 ]; then
    go list -m -u -f '{{if .Deprecated}}{{.Path}}@{{.Version}}: {{.Deprecated}}{{end}}' all 2>/dev/null | grep . || true
  else
    echo "   (pass --verbose to list them; most are requirements of golang-migrate's"
    echo "    cloud storage drivers and are never imported - see the per-module"
    echo "    'actually imports' sections below for the actionable ones)"
  fi

  for d in "${DIRS[@]}"; do
    audit_module "$d"
  done

  if [ -f "$PLATFORM/go.mod" ]; then
    section "$PLATFORM: how the other modules use it"
    local p cons=() r
    p=$(awk '/^module /{print $2; exit}' "$PLATFORM/go.mod")
    for d in "${DIRS[@]}"; do
      r=${d#"$ROOT"/}
      [ "$r" = "$PLATFORM" ] || cons+=("./$r/...")
    done

    echo "-- platform functions unreachable from the other modules"
    if [ "${#cons[@]}" -gt 0 ]; then
      deadcode -test -filter "^${p}" "${cons[@]}" 2>&1 || true
      echo "-- platform packages that no other module imports"
      comm -23 <(go list "./$PLATFORM/..." | sort) <(go list -deps "${cons[@]}" | sort) || true
    else
      echo "   (no consumer modules)"
    fi
  fi

  section "Summary"
  printf 'vulnerabilities / go.mod drift (hard): %s\n' "$HARD"
  printf 'deprecated APIs / dead code (soft):    %s\n' "$SOFT"
  if [ "$HARD" -gt 0 ]; then
    echo "RESULT: FAIL"
  elif [ "$STRICT" = 1 ] && [ "$SOFT" -gt 0 ]; then
    echo "RESULT: FAIL (--strict)"
  else
    echo "RESULT: PASS"
  fi
}

# Stream through tee, with main in a subshell so the counters have to be handed
# back out of band. Waiting on a process substitution would deadlock: tee reads
# until this shell closes stdout, which it never does while waiting for tee.
STATS=$(mktemp)
trap 'rm -f "$STATS"' EXIT

( main; printf '%s %s\n' "$HARD" "$SOFT" > "$STATS" ) 2>&1 | tee "$OUT"

echo "Output saved to $OUT"

# Empty STATS means main exited early (die / preflight failure): treat it as a
# setup error rather than a clean pass.
if [ -s "$STATS" ]; then
  read -r HARD SOFT < "$STATS"
else
  echo "RESULT: ERROR (audit did not complete)"
  exit 2
fi
rm -f "$STATS"

if [ "$HARD" -gt 0 ]; then exit 1; fi
if [ "$STRICT" = 1 ] && [ "$SOFT" -gt 0 ]; then exit 1; fi
exit 0
