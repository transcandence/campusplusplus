-- 0005_cleaning_partners.down.sql
-- Reverts exactly what 0005 up creates: the three partner tables and the
-- company_id column, trigger and constraint on cleaning_shifts.
-- Destructive for partner data (companies, roster, keys). No existing table is
-- dropped, and no existing shift row is deleted.

BEGIN;

DROP TRIGGER IF EXISTS trg_cleaning_companies_adopt ON cleaning_companies;
DROP FUNCTION IF EXISTS housing_cleaning_companies_adopt_shifts();
DROP TRIGGER IF EXISTS trg_cleaning_shifts_company ON cleaning_shifts;
DROP FUNCTION IF EXISTS housing_cleaning_shifts_set_company();

DROP INDEX IF EXISTS idx_cleaning_shifts_company_date;
ALTER TABLE cleaning_shifts DROP CONSTRAINT IF EXISTS fk_cleaning_shifts_company_campus;
ALTER TABLE cleaning_shifts DROP COLUMN IF EXISTS company_id;

-- Children first. No CASCADE: safe only because the shifts column that
-- referenced cleaning_companies was dropped above.
DROP TABLE IF EXISTS partner_api_keys;
DROP TABLE IF EXISTS partner_operators;
DROP TABLE IF EXISTS cleaning_companies;

COMMIT;
