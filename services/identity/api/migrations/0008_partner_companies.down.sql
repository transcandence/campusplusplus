-- 0007_partner_companies.down.sql
-- Reverse of 0007_partner_companies.up.sql.
--
-- Drop in reverse FK order: the roster and the keys reference companies, so
-- companies goes last. Dropping each table also drops its indexes.

DROP TABLE IF EXISTS partner_operators;
DROP TABLE IF EXISTS partner_api_keys;
DROP TABLE IF EXISTS partner_companies;
