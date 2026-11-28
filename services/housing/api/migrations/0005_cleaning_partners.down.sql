-- 0005_cleaning_partners.down.sql

BEGIN;

DROP TRIGGER IF EXISTS trg_cleaning_companies_adopt ON cleaning_companies;
DROP FUNCTION IF EXISTS housing_cleaning_companies_adopt_shifts();
DROP TRIGGER IF EXISTS trg_cleaning_shifts_company ON cleaning_shifts;
DROP FUNCTION IF EXISTS housing_cleaning_shifts_set_company();

-- Shifts
DROP INDEX IF EXISTS idx_cleaning_shifts_partner_operator_date;
DROP INDEX IF EXISTS idx_cleaning_shifts_company_date;
ALTER TABLE cleaning_shifts
    DROP CONSTRAINT IF EXISTS ck_cleaning_shifts_partner_has_company,
    DROP CONSTRAINT IF EXISTS fk_cleaning_shifts_partner_operator,
    DROP CONSTRAINT IF EXISTS fk_cleaning_shifts_company_campus;
ALTER TABLE cleaning_shifts
    DROP COLUMN IF EXISTS partner_operator_id,
    DROP COLUMN IF EXISTS company_id;

-- Assignments
ALTER TABLE housekeeper_assignments
    DROP CONSTRAINT IF EXISTS ck_housekeeper_assignments_has_subject,
    DROP CONSTRAINT IF EXISTS fk_housekeeper_assignments_partner_operator,
    DROP CONSTRAINT IF EXISTS uq_housekeeper_assignments_partner_operator;
DELETE FROM housekeeper_assignments WHERE user_id IS NULL;
ALTER TABLE housekeeper_assignments DROP COLUMN IF EXISTS partner_operator_id;
ALTER TABLE housekeeper_assignments ALTER COLUMN user_id SET NOT NULL;

-- referencing these tables (shifts, assignments) was dropped above.
DROP TABLE IF EXISTS partner_api_keys;
DROP TABLE IF EXISTS partner_operators;
DROP TABLE IF EXISTS cleaning_companies;

-- Depended on by fk_partner_operators_residence, so drop after the tables.
ALTER TABLE residences DROP CONSTRAINT IF EXISTS uq_residences_id_campus;

COMMIT; 