#!/bin/sh
set -eu

: "${PGHOST:=postgres}"
: "${PGPORT:=5432}"
: "${PGUSER:?PGUSER must be set}"
: "${PGPASSWORD:?PGPASSWORD must be set}"

BACKUP_DIR="${BACKUP_DIR:-/backups}"
DB="${2:-}"
FILE="${1:-}"

if [ -z "$FILE" ] || [ -z "$DB" ]; then
    echo "usage: restore.sh <dump-file> <campus_identity|campus_housing>" >&2
    exit 1
fi

case "$DB" in
    campus_identity)
        DB_OWNER="${POSTGRES_IDENTITY_USER:?POSTGRES_IDENTITY_USER must be set}"
        DB_OWNER_PASSWORD="${POSTGRES_IDENTITY_PASSWORD:?POSTGRES_IDENTITY_PASSWORD must be set}"
        ;;
    campus_housing)
        DB_OWNER="${POSTGRES_HOUSING_USER:?POSTGRES_HOUSING_USER must be set}"
        DB_OWNER_PASSWORD="${POSTGRES_HOUSING_PASSWORD:?POSTGRES_HOUSING_PASSWORD must be set}"
        ;;
    *)
        echo "unsupported database: $DB" >&2
        exit 1
        ;;
esac

if [ ! -f "$FILE" ]; then
    FILE="$BACKUP_DIR/$FILE"
fi
if [ ! -f "$FILE" ]; then
    echo "dump file not found: $FILE" >&2
    exit 1
fi

export PGPASSWORD

exec 9>"$BACKUP_DIR/.backup.lock"
if ! flock -n 9; then
    echo "a backup or restore is already running; try again later" >&2
    exit 1
fi

if ! pg_restore --list "$FILE" >/dev/null; then
    echo "not a valid pg_dump custom-format archive: $FILE" >&2
    exit 1
fi

echo "restoring ${DB} from ${FILE}"

psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d postgres -v ON_ERROR_STOP=1 \
    -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '${DB}' AND pid <> pg_backend_pid();" \
    >/dev/null

dropdb --if-exists -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" "$DB"
createdb -O "$DB_OWNER" -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" "$DB"

# Restore the per-database isolation that initdb gives a fresh volume.
psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d postgres -v ON_ERROR_STOP=1 \
    --set db="$DB" --set owner="$DB_OWNER" --quiet <<-'SQL'
	REVOKE ALL ON DATABASE :"db" FROM PUBLIC;
	GRANT ALL ON DATABASE :"db" TO :"owner";
SQL

# Restore as the database owner so restored objects belong to the service role.
PGPASSWORD="$DB_OWNER_PASSWORD" pg_restore \
    --exit-on-error \
    --no-owner \
    --no-privileges \
    -h "$PGHOST" \
    -p "$PGPORT" \
    -U "$DB_OWNER" \
    -d "$DB" \
    "$FILE"

table_count="$(PGPASSWORD="$DB_OWNER_PASSWORD" psql -h "$PGHOST" -p "$PGPORT" -U "$DB_OWNER" -d "$DB" -Atc \
    "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public';")"

echo "restore complete: ${DB} (${table_count} public tables)"
echo "If the dump predates current migrations, run the service migration next."
