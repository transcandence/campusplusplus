#!/bin/sh
set -eu

umask 077

: "${PGHOST:=postgres}"
: "${PGPORT:=5432}"
: "${PGUSER:?PGUSER must be set}"
: "${PGPASSWORD:?PGPASSWORD must be set}"

BACKUP_DIR="${BACKUP_DIR:-/backups}"
KEEP="${KEEP:-7}"
DATABASES="${DATABASES:-campus_identity campus_housing}"

export PGPASSWORD

mkdir -p "$BACKUP_DIR"

exec 9>"$BACKUP_DIR/.backup.lock"
if ! flock -n 9; then
    echo "backup already running; skipping this run"
    exit 0
fi

timestamp="$(date -u +%Y%m%dT%H%M%SZ)"

for db in $DATABASES; do
    file="$BACKUP_DIR/${db}_${timestamp}.dump"
    echo "backing up ${db} to ${file}"

    if ! pg_dump \
        -h "$PGHOST" \
        -p "$PGPORT" \
        -U "$PGUSER" \
        -Fc \
        --no-owner \
        --no-privileges \
        -f "$file" \
        "$db"; then
        rm -f "$file"
        echo "backup failed for ${db}" >&2
        exit 1
    fi

    ls -1t "$BACKUP_DIR/${db}_"*.dump 2>/dev/null |
        tail -n +$((KEEP + 1)) |
        while IFS= read -r old; do
            rm -f "$old"
            echo "removed old backup ${old}"
        done
done

cd "$BACKUP_DIR"
sha256sum ./*.dump > SHA256SUMS.tmp
mv SHA256SUMS.tmp SHA256SUMS

echo "backup complete: ${timestamp}"
