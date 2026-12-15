-- 0011_partner_company_name_unique.up.sql
--
-- Company names are the operator-facing handle used by every `partner-company`
-- command (`--name`), which resolves them to a single id. Without uniqueness a
-- duplicate name makes every command refuse the name, including delete.
--
-- If this migration fails with the duplicate-name error below, resolve the
-- duplicates first:
--   SELECT name, array_agg(id) FROM partner_companies GROUP BY name HAVING count(*) > 1;
--   -- delete or rename the extra rows (partner-company delete --name ...),
--   -- then re-run the migration.
--
-- Names are compared exactly (case-sensitive), matching resolveCompanyID in
-- cmd/partner-company/company.go. Case-insensitive uniqueness would need a
-- UNIQUE index on lower(name) and a matching lookup change; that is a separate
-- decision.
--
-- No BEGIN/COMMIT: the migration runner wraps the file in a transaction.

DO $$
DECLARE
    dup RECORD;
BEGIN
    FOR dup IN
        SELECT name, array_agg(id ORDER BY id) AS ids
          FROM partner_companies
         GROUP BY name
        HAVING count(*) > 1
    LOOP
        RAISE EXCEPTION 'duplicate partner company name % (ids: %)', dup.name, dup.ids;
    END LOOP;
END
$$;

ALTER TABLE partner_companies
    ADD CONSTRAINT partner_companies_name_key UNIQUE (name);
