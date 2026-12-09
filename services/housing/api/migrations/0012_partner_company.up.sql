-- 0005_partner_company.up.sql
-- Housing Service: scope cleaning shifts to a partner company.
--
-- partner_company_id is an external id to Identity's partner_companies. It is
-- not a foreign key because that table lives in the Identity database. It is
-- nullable: staff-created assignments and pre-partner rows have no company.
--
-- ADR 0001 (docs/adr/0001-partner-api-split.md): the partner shifts endpoint
-- filters through housekeeper_assignments.partner_company_id, so Housing can
-- scope shifts without calling Identity on the hot path. The residence stays
-- internal and is not part of the partner contract.

ALTER TABLE housekeeper_assignments
    ADD COLUMN IF NOT EXISTS partner_company_id BIGINT;

CREATE INDEX IF NOT EXISTS idx_housekeeper_assignments_partner_company_id
    ON housekeeper_assignments (partner_company_id);
