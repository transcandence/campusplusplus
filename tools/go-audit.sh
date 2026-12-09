#!/usr/bin/env bash
# tools/go-audit.sh - audit every Go module in the workspace for
# deprecated, unused/dead and vulnerable code.
#
# Usage: tools/go-audit.sh [--fix] [output-file]
#   (default)  report only; output goes to /tmp/go-audit.txt
#   --fix      first bump vulnerable deps + run `go mod tidy` in every module
#
# Needs on PATH: go, deadcode, govulncheck
#   nix shell nixpkgs#go-tools nixpkgs#gotools nixpkgs#govulncheck
set -uo pipefail
cd "$(git rev-parse --show-toplevel)" || exit 1
ROOT=$PWD

FIX=0
OUT=/tmp/go-audit.txt
for a in "$@"; do
  case "$a" in --fix) FIX=1 ;; *) OUT=$a ;; esac
done

PLATFORM=platform/go
# Versions that govulncheck reported as fixed. Update when you re-run.
BUMPS=(
  golang.org/x/net@v0.60.0
  golang.org/x/text@v0.41.0
  google.golang.org/grpc@v1.83.1
  github.com/quic-go/quic-go@v0.59.1
)

# staticcheck must be built with a Go at least as new as the modules.
# Build it once with the local toolchain and cache it.
TOOLS="${XDG_CACHE_HOME:-$HOME/.cache}/go-audit/bin"
mkdir -p "$TOOLS"
if [ ! -x "$TOOLS/staticcheck" ]; then
  ( cd "$TOOLS" && GOTOOLCHAIN=local GOBIN="$TOOLS" \
      go install honnef.co/go/tools/cmd/staticcheck@v0.6.1 ) \
    || echo "WARN: could not build staticcheck"
fi
export PATH="$TOOLS:$PATH"
for t in staticcheck deadcode govulncheck; do
  command -v "$t" >/dev/null || echo "WARN: $t not found on PATH"
done

mapfile -t DIRS < <(go list -m -f '{{.Dir}}')
section() { printf '\n######## %s\n' "$*"; }

fix() {
  if ! git diff --quiet HEAD -- '*go.mod' '*go.sum' '*go.work'; then
    echo "Refusing --fix: uncommitted go.mod/go.sum/go.work changes. Commit or stash first."
    exit 1
  fi
  for d in "${DIRS[@]}"; do
    section "FIX ${d#$ROOT/}"
    ( cd "$d" || exit
      for b in "${BUMPS[@]}"; do
        m=${b%@*}
        if grep -qE "^[[:space:]]*(require[[:space:]]+)?${m//./\\.}[[:space:]]" go.mod; then
          echo "go get $b"; go get "$b"
        fi
      done
      go mod tidy )
  done
  echo; echo "Review the changes with: git diff -- '*go.mod' '*go.sum'"
}

main() {
  [ "$FIX" = 1 ] && fix

  section "Toolchain"
  go version
  grep -H '^go ' go.work
  for d in "${DIRS[@]}"; do grep -H '^go ' "$d/go.mod"; done

  section "Deprecated modules (whole workspace)"
  go list -m -u -f '{{if .Deprecated}}{{.Path}}@{{.Version}}: {{.Deprecated}}{{end}}' all | grep .
  mapfile -t DEPR < <(go list -m -u -f '{{if .Deprecated}}{{.Path}}{{end}}' all | grep .)

  for d in "${DIRS[@]}"; do
    rel=${d#$ROOT/}
    section "$rel"
    ( cd "$d" || exit
      echo "-- staticcheck (deprecated APIs SA1019, unused code U1000)"
      staticcheck -checks SA1019,U1000 ./...

      echo "-- go mod tidy -diff (unused/missing requirements)"
      go mod tidy -diff

      if [ "$rel" = "$PLATFORM" ]; then
        echo "-- deadcode: skipped here, see the platform section below"
      else
        echo "-- deadcode (unreachable functions)"
        deadcode -test ./...
      fi

      if [ "${#DEPR[@]}" -gt 0 ]; then
        echo "-- deprecated modules this module actually needs (and why)"
        go mod why -m "${DEPR[@]}" 2>&1 | awk '
          /^# /          { hdr=$0; shown=0; next }
          /does not need/ { next }
          { if (!shown) { print hdr; shown=1 } print "   " $0 }'
      fi

      echo "-- govulncheck (summary)"
      govulncheck ./... 2>&1 | grep -E '^(Vulnerability #|Your code|No vulnerabilities)|^ +(Found|Fixed) in:' )
  done

  if [ -f "$PLATFORM/go.mod" ]; then
    section "$PLATFORM: how the other modules use it"
    P=$(awk '/^module /{print $2; exit}' "$PLATFORM/go.mod")
    CONS=()
    for d in "${DIRS[@]}"; do
      r=${d#$ROOT/}
      [ "$r" = "$PLATFORM" ] || CONS+=("./$r/...")
    done
    echo "-- platform functions unreachable from the other modules"
    deadcode -test -filter "^${P}" "${CONS[@]}"
    echo "-- platform packages that no other module imports"
    comm -23 <(go list "./$PLATFORM/..." | sort) <(go list -deps "${CONS[@]}" | sort)
  fi

  echo; echo "Done. Output saved to $OUT"
}

main 2>&1 | tee "$OUT"
