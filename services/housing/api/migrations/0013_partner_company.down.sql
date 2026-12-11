-- 0005_partner_company.down.sql
-- Reverse of 0005_partner_company.up.sql.
--
-- Drops the company scoping column and its index. Assignments themselves are
-- untouched; only the partner attribution is lost.

DROP INDEX IF EXISTS idx_housekeeper_assignments_partner_company_id;

ALTER TABLE housekeeper_assignments
    DROP COLUMN IF EXISTS partner_company_id;
