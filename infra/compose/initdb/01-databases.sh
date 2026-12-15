#!/bin/sh
set -eu

: "${POSTGRES_USER:?POSTGRES_USER must be set}"
: "${POSTGRES_IDENTITY_USER:?POSTGRES_IDENTITY_USER must be set}"
: "${POSTGRES_IDENTITY_PASSWORD:?POSTGRES_IDENTITY_PASSWORD must be set}"
: "${POSTGRES_HOUSING_USER:?POSTGRES_HOUSING_USER must be set}"
: "${POSTGRES_HOUSING_PASSWORD:?POSTGRES_HOUSING_PASSWORD must be set}"

# One role per service database. Each role owns its database and has exclusive
# CONNECT access to it; POSTGRES_USER remains the bootstrap/admin role.
psql -v ON_ERROR_STOP=1 \
  --username "$POSTGRES_USER" \
  --dbname "${POSTGRES_DB:-postgres}" \
  --set identity_user="$POSTGRES_IDENTITY_USER" \
  --set identity_password="$POSTGRES_IDENTITY_PASSWORD" \
  --set housing_user="$POSTGRES_HOUSING_USER" \
  --set housing_password="$POSTGRES_HOUSING_PASSWORD" \
  --quiet <<-'SQL'
	SELECT format('CREATE ROLE %I LOGIN PASSWORD %L', :'identity_user', :'identity_password')
	WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'identity_user')
	\gexec

	SELECT format('ALTER ROLE %I WITH LOGIN PASSWORD %L', :'identity_user', :'identity_password')
	\gexec

	SELECT format('CREATE ROLE %I LOGIN PASSWORD %L', :'housing_user', :'housing_password')
	WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'housing_user')
	\gexec

	SELECT format('ALTER ROLE %I WITH LOGIN PASSWORD %L', :'housing_user', :'housing_password')
	\gexec

	SELECT format('CREATE DATABASE %I OWNER %I', 'campus_identity', :'identity_user')
	WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'campus_identity')
	\gexec

	SELECT format('CREATE DATABASE %I OWNER %I', 'campus_housing', :'housing_user')
	WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'campus_housing')
	\gexec

	ALTER DATABASE campus_identity OWNER TO :"identity_user";
	ALTER DATABASE campus_housing OWNER TO :"housing_user";

	REVOKE ALL ON DATABASE campus_identity FROM PUBLIC;
	GRANT ALL ON DATABASE campus_identity TO :"identity_user";

	REVOKE ALL ON DATABASE campus_housing FROM PUBLIC;
	GRANT ALL ON DATABASE campus_housing TO :"housing_user";
SQL

echo "01-databases: roles and databases ready."
