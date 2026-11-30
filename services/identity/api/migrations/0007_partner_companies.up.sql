-- 0007_partner_companies.up.sql
--
-- Cleaning-partner tenancy: companies, their API keys, and their operator
-- roster. This is the Identity half of the partner surface (ADR 0001,
-- docs/adr/0001-partner-api-split.md).
--
-- The partner surface is residence-blind: where an operator works is Housing
-- data (housekeeper_assignments). Nothing here stores or projects a
-- residence, and onboarding does not call Housing.
--
-- Why these tables live in Identity:
--   * an operator is a users row (role = 'worker',
--     worker_role = 'housekeeper_operator');
--   * a partner key authenticates a company, and Identity is the service the
--     gateway calls to introspect it;
--   * the roster answers "which operators belong to which company", which is
--     account ownership, not scheduling.
--
-- Types: campuses.id and users.id are INTEGER, so the FKs that point at them
-- are INTEGER too. New surrogate keys use BIGSERIAL for headroom; the
-- external partner_company_id copied into Housing is BIGINT to match.
--
-- No BEGIN/COMMIT: the migration runner wraps the file in a transaction.

CREATE TABLE IF NOT EXISTS partner_companies (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL,
    campus_id  INTEGER     NOT NULL REFERENCES campuses(id) ON DELETE RESTRICT,
    status     TEXT        NOT NULL DEFAULT 'active'
               CHECK (status IN ('active', 'suspended')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- key_hash is the SHA-256 of the raw key. The raw key is shown once at
-- issuance and never stored. UNIQUE gives the introspection lookup its index.
CREATE TABLE IF NOT EXISTS partner_api_keys (
    id           BIGSERIAL PRIMARY KEY,
    company_id   BIGINT NOT NULL REFERENCES partner_companies(id) ON DELETE CASCADE,
    key_hash     BYTEA  NOT NULL UNIQUE,
    label        TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);

-- One row per operator on a company's roster. Offboarding is a soft delete
-- (offboarded_at), so audit history survives. company_id is RESTRICT: a
-- company with roster rows cannot be deleted out from under them.
CREATE TABLE IF NOT EXISTS partner_operators (
    user_id       INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    company_id    BIGINT  NOT NULL REFERENCES partner_companies(id) ON DELETE RESTRICT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    offboarded_at TIMESTAMPTZ
);

-- Roster listing: active operators of one company.
CREATE INDEX IF NOT EXISTS partner_operators_roster_idx
    ON partner_operators (company_id) WHERE offboarded_at IS NULL;
