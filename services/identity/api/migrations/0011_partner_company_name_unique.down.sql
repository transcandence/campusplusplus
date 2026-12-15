-- 0011_partner_company_name_unique.down.sql

ALTER TABLE partner_companies
    DROP CONSTRAINT IF EXISTS partner_companies_name_key;
