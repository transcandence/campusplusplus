#!/bin/sh
set -eu

role=prometheus

if [ -z "${POSTGRES_EXPORTER_PASSWORD:-}" ]; then
  echo "02-prometheus-user: POSTGRES_EXPORTER_PASSWORD is not set; skipping ${role}" >&2
  exit 0
fi

psql -v ON_ERROR_STOP=1 \
  --username "$POSTGRES_USER" \
  --dbname "${POSTGRES_DB:-postgres}" \
  --set pw="$POSTGRES_EXPORTER_PASSWORD" \
  --quiet <<-'SQL'
	DO $$
	BEGIN
	    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'prometheus') THEN
	        CREATE ROLE prometheus LOGIN;
	    END IF;
	END
	$$;

	ALTER ROLE prometheus WITH LOGIN PASSWORD :'pw';
	GRANT pg_monitor TO prometheus;
	SQL

echo "02-prometheus-user: role ${role} ready."
