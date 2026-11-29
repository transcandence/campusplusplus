-- 0005_cleaning_partners.up.sql
-- SCRUM-148 Cleaning Partner API (roster-only, residence-blind).
--   A1 cleaning_shifts has campus_id, shift_date and operator_id (Identity user id).
--   A2 set_updated_at() exists (0001); campuses(id) is INTEGER.
-- Design:
--   * No partner table references residences. The public API cannot see them.
--   * housekeeper_assignments and the internal shift columns are untouched.
--   * A partner sees a shift when its operator_id equals a roster row's
--     identity_user_id (set by Identity linking, owned by another team) and the
--     shift's campus belongs to the partner's company.

BEGIN;

-- 1. Companies: one per campus ------------------------------------------------
CREATE TABLE cleaning_companies (
    id         SERIAL PRIMARY KEY,
    campus_id  INTEGER NOT NULL UNIQUE REFERENCES campuses(id) ON DELETE RESTRICT,
    name       VARCHAR(120) NOT NULL,
    slug       VARCHAR(60)  NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- target for the composite FK from cleaning_shifts
    CONSTRAINT uq_cleaning_companies_id_campus UNIQUE (id, campus_id)
);

CREATE TRIGGER trg_cleaning_companies_updated_at
    BEFORE UPDATE ON cleaning_companies
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 2. Roster ------------------------------------------------------------------
CREATE TABLE partner_operators (
    id               SERIAL PRIMARY KEY,
    company_id       INTEGER NOT NULL REFERENCES cleaning_companies(id) ON DELETE CASCADE,
    identity_user_id INTEGER,  -- same type as Identity users.id; NULL until linked
    first_name       VARCHAR(80)  NOT NULL,
    last_name        VARCHAR(80)  NOT NULL,
    email            VARCHAR(320) NOT NULL,
    phone            VARCHAR(32),
    status           TEXT NOT NULL DEFAULT 'active',
    offboarded_at    TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_partner_operators_identity_user UNIQUE (identity_user_id),
    CONSTRAINT ck_partner_operators_status CHECK (status IN ('active', 'inactive')),
    CONSTRAINT ck_partner_operators_offboarded
        CHECK (status = 'active' OR offboarded_at IS NOT NULL)
);

-- Duplicate-email rule: per company, active operators only, case-insensitive.
CREATE UNIQUE INDEX uq_partner_operators_active_email
    ON partner_operators (company_id, lower(email))
    WHERE status = 'active';

CREATE INDEX idx_partner_operators_company_status
    ON partner_operators (company_id, status);

CREATE TRIGGER trg_partner_operators_updated_at
    BEFORE UPDATE ON partner_operators
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 3. API keys ----------------------------------------------------------------
CREATE TABLE partner_api_keys (
    id           SERIAL PRIMARY KEY,
    company_id   INTEGER NOT NULL REFERENCES cleaning_companies(id) ON DELETE CASCADE,
    key_hash     BYTEA NOT NULL UNIQUE,  -- sha256(pepper || raw key)
    label        VARCHAR(80) NOT NULL,
    revoked_at   TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_partner_api_keys_company ON partner_api_keys (company_id);

-- 4. Shifts: tenant scope ------------------------------------------------------
ALTER TABLE cleaning_shifts
    ADD COLUMN company_id INTEGER;

-- Safety net: a shift's company must own the shift's campus.
ALTER TABLE cleaning_shifts
    ADD CONSTRAINT fk_cleaning_shifts_company_campus
        FOREIGN KEY (company_id, campus_id)
        REFERENCES cleaning_companies (id, campus_id) ON DELETE RESTRICT;

CREATE INDEX idx_cleaning_shifts_company_date
    ON cleaning_shifts (company_id, shift_date);

-- 5. Derive company_id so internal shift code does not have to set it ---------
CREATE OR REPLACE FUNCTION housing_cleaning_shifts_set_company() RETURNS trigger AS $$
BEGIN
    -- no company on this campus leaves company_id NULL
    SELECT id INTO NEW.company_id
    FROM cleaning_companies
    WHERE campus_id = NEW.campus_id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_cleaning_shifts_company ON cleaning_shifts;
CREATE TRIGGER trg_cleaning_shifts_company
    BEFORE INSERT OR UPDATE OF campus_id ON cleaning_shifts
    FOR EACH ROW EXECUTE FUNCTION housing_cleaning_shifts_set_company();

-- A company created after shifts exist adopts its campus's shifts.
-- Side effect: bumps updated_at once on each of those shifts (updated_at trigger).
-- cleaning_companies.campus_id is treated as immutable; moving a company needs
-- its own migration.
CREATE OR REPLACE FUNCTION housing_cleaning_companies_adopt_shifts() RETURNS trigger AS $$
BEGIN
    UPDATE cleaning_shifts SET company_id = NEW.id WHERE campus_id = NEW.campus_id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_cleaning_companies_adopt ON cleaning_companies;
CREATE TRIGGER trg_cleaning_companies_adopt
    AFTER INSERT ON cleaning_companies
    FOR EACH ROW EXECUTE FUNCTION housing_cleaning_companies_adopt_shifts();

COMMIT;
