#!/usr/bin/env bash
# Run the E2E simulation collections in order with Newman, carrying the
# environment (dataset, tokens, ids) from each collection to the next.
#
# Usage:
#   ./run-e2e.sh [collection-substring ...] [-- <extra newman args>...]
#
# Examples:
#   ./run-e2e.sh
#   ./run-e2e.sh 01-auth 02-housing-manager
#   ./run-e2e.sh -- --env-var adminEmail=you@campus.ma \
#                     --env-var adminPassword='...' \
#                     --env-var partnerApiKey='...' \
#                     --env-var cfgNumPartnerOperators=50 \
#                     --env-var cfgNmax=400 \
#                     --env-var cfgBookingWindowStart=00:00 \
#                     --env-var cfgBookingWindowEnd=23:59 \
#                     --env-var cfgBookingDateOffsetDays=0
#
# Secrets and run-shaping values are passed as Newman --env-var at run
# time (see README.md); nothing secret is stored in the tracked env file.
# The environment file is copied to a temp file that Newman updates in
# place between collections, so a run never dirties the tracked skeleton.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENV_FILE="$SCRIPT_DIR/campus.e2e.postman_environment.json"
DELAY="${NEWMAN_DELAY:-250}"

FILTERS=()
EXTRA_ARGS=()
seen_sep=0
for arg in "$@"; do
  if [ "$seen_sep" = 1 ]; then
    EXTRA_ARGS+=("$arg")
  elif [ "$arg" = "--" ]; then
    seen_sep=1
  else
    FILTERS+=("$arg")
  fi
done

shopt -s nullglob
ALL_COLLECTIONS=("$SCRIPT_DIR"/[0-9][0-9]-*.collection.json)
if [ "${#ALL_COLLECTIONS[@]}" = 0 ]; then
  echo "no collections yet in $SCRIPT_DIR (expected NN-*.collection.json)" >&2
  exit 1
fi

COLLECTIONS=()
for coll in "${ALL_COLLECTIONS[@]}"; do
  if [ "${#FILTERS[@]}" = 0 ]; then
    COLLECTIONS+=("$coll")
    continue
  fi
  for f in "${FILTERS[@]}"; do
    case "$coll" in
      *"$f"*) COLLECTIONS+=("$coll"); break ;;
    esac
  done
done

WORK_ENV="$(mktemp)"
trap 'rm -f "$WORK_ENV"' EXIT
cp "$ENV_FILE" "$WORK_ENV"

for coll in "${COLLECTIONS[@]}"; do
  echo "==> $(basename "$coll")"
  npx newman run "$coll" \
    -e "$WORK_ENV" \
    --export-environment "$WORK_ENV" \
    --insecure \
    --delay-request "$DELAY" \
    "${EXTRA_ARGS[@]}"

  # Partner-shifts visibility needs housing housekeeper_assignments rows
  # (partner_company_id), which no HTTP endpoint writes. Bridge them from
  # the exported environment after the supervisor assignment step.
  case "$(basename "$coll")" in
    07-*)
      if [ "${E2E_BRIDGE_PARTNER_ASSIGNMENTS:-1}" != "0" ]; then
        echo "==> bridge partner assignments (housekeeper_assignments)"
        E2E_ENV_FILE="$WORK_ENV" python3 "$SCRIPT_DIR/bridge-partner-assignments.py" \
          || echo "bridge failed/skipped (see above) - 08-get-shifts assertions may fail" >&2
      fi
      ;;
  esac
done

echo "==> all selected collections passed"
