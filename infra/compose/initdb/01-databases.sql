CREATE DATABASE campus_identity;
CREATE DATABASE campus_housing;
CREATE USER prometheus WITH PASSWORD '${POSTGRES_EXPORTER_PASSWORD}';
GRANT pg_monitor TO prometheus;