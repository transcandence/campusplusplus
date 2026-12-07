#!/usr/bin/env bash
#
# build-docs.sh — build (or serve) the API reference site.
#
#   ./build-docs.sh [-o DIR] [-t TITLE] [-i 0|1]     build
#   ./build-docs.sh --serve [-p PORT] [-o DIR]       serve an existing build
#
# Discovers OpenAPI specs the same way everywhere:
#   services/<service>/contracts/*.{yaml,yml} with a top-level openapi:/swagger:
#   plus any other *.yaml|*.yml|*.json in the repo carrying that key.
#
# Each spec becomes one self-contained HTML page (tools/docs/build-docs.mjs,
# which drives the official @redocly/cli). Nothing is installed globally.

set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
root_dir="$(cd -- "$script_dir/../.." && pwd)"

out_dir="docs"
title="Campus++ API Reference"
include_internal="1"
mode="build"
port="8080"
port_was_given="0"

die() {
  printf 'build-docs: error: %s\n' "$1" >&2
  exit 1
}

usage() {
  cat <<'EOF'
Usage: tools/docs/build-docs.sh [options]

Build one self-contained HTML page per OpenAPI spec, plus index.html.
Pages are written to the output directory and need no network to view.

Build options:
  -o, --out-dir DIR        Output directory (default: docs)
  -t, --title TEXT         Site title
  -i, --include-internal  1 = public + internal specs (default), 0 = public only

Serve options:
  -s, --serve              Serve an existing build instead of rebuilding
  -p, --port PORT          Starting port (default: 8080; the default port
                           moves up if busy, an explicit one must be free)

  -h, --help               Show this help
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    -o | --out-dir) out_dir="${2:-}"; [ -n "$out_dir" ] || die "missing value for $1"; shift 2 ;;
    -t | --title) title="${2:-}"; [ -n "$title" ] || die "missing value for $1"; shift 2 ;;
    -i | --include-internal) include_internal="${2:-}"; [ -n "$include_internal" ] || die "missing value for $1"; shift 2 ;;
    -s | --serve) mode="serve"; shift ;;
    -p | --port) port="${2:-}"; [ -n "$port" ] || die "missing value for $1"; port_was_given="1"; shift 2 ;;
    -h | --help) usage; exit 0 ;;
    -*) die "unknown option $1 (try --help)" ;;
    *) die "unexpected argument $1 (try --help)" ;;
  esac
done

case "$include_internal" in
  0 | 1) ;;
  *) die "--include-internal must be 0 or 1 (got '$include_internal')" ;;
esac

cd "$root_dir"

# --- serving -----------------------------------------------------------------

port_free() {
  python3 - "$1" <<'PY'
import socket, sys
s = socket.socket()
s.settimeout(0.2)
sys.exit(0 if s.connect_ex(("127.0.0.1", int(sys.argv[1]))) else 1)
PY
}

serve() {
  command -v python3 >/dev/null 2>&1 || die "python3 not found (install Python 3 and retry)"
  [ -d "$out_dir" ] || die "nothing to serve in '$out_dir' (run the build first)"

  if ! port_free "$port"; then
    if [ "$port_was_given" = "1" ]; then
      die "port $port is already in use; stop whatever owns it or pass --port <other>"
    fi
    start="$port"
    while ! port_free "$port"; do
      port=$((port + 1))
      [ $((port - start)) -le 20 ] || die "no free port in $start-$port; pass --port <port>"
    done
    printf 'build-docs: port %s is busy, using %s\n' "$start" "$port"
  fi

  printf '\nServing %s at http://127.0.0.1:%s/\n' "$out_dir" "$port"
  printf 'Press Ctrl+C to stop.\n\n'
  exec python3 -m http.server "$port" --bind 127.0.0.1 --directory "$out_dir"
}

if [ "$mode" = "serve" ]; then
  serve
fi

# --- discovery ---------------------------------------------------------------

command -v node >/dev/null 2>&1 || die "node not found (install Node.js 18+ and retry)"

specs=()
for f in services/*/contracts/*.yaml services/*/contracts/*.yml; do
  [ -f "$f" ] || continue
  if [ "$include_internal" = "0" ]; then
    case "$f" in
      *.public.yaml | *.public.yml) ;;
      *) continue ;;
    esac
  fi
  if grep -qE '^(openapi|swagger):' "$f"; then specs+=("$f"); fi
done

extras=()
while IFS= read -r f; do
  [ -n "$f" ] || continue
  case "$f" in
    services/*/contracts/*) continue ;;
  esac
  if [ "$include_internal" = "0" ]; then
    case "$f" in
      *.public.yaml | *.public.yml | *.public.json) ;;
      *) continue ;;
    esac
  fi
  extras+=("$f")
done < <(
  grep -rlE '^(openapi|swagger):' \
    --include='*.yaml' --include='*.yml' --include='*.json' \
    --exclude-dir=node_modules --exclude-dir=.git --exclude-dir=.next . 2>/dev/null \
    | sed 's|^\./||' | sort || true
)

if [ "${#extras[@]}" -gt 0 ]; then
  printf 'build-docs: OpenAPI specs outside services/*/contracts/:\n'
  printf '  %s\n' "${extras[@]}"
  specs+=("${extras[@]}")
fi

if [ "${#specs[@]}" -eq 0 ]; then
  printf 'build-docs: error: no OpenAPI specs found\n' >&2
  printf '  looked in services/*/contracts/*.{yaml,yml} and anywhere else with a top-level openapi:/swagger: key\n' >&2
  exit 1
fi

printf 'build-docs: %s OpenAPI spec(s)\n' "${#specs[@]}"
mkdir -p "$out_dir"
node "$script_dir/build-docs.mjs" "${specs[@]}" -o "$out_dir" -t "$title"
