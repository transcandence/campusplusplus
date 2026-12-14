package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PartnerKeyRepository struct {
	db *pgxpool.Pool
}

func NewPartnerKeyRepository(db *pgxpool.Pool) *PartnerKeyRepository {
	return &PartnerKeyRepository{db: db}
}

// ActivePartnerKey is one usable partner key: it is not revoked and its company
// is active. KeyHash is the lowercase hex SHA-256 digest of the raw key.
type ActivePartnerKey struct {
	KeyHash   string
	KeyID     int64
	CompanyID int64
	CampusID  int64
}

// listActivePartnerKeysQuery selects exactly what the gateway may authenticate
// against: a key is usable only while it is not revoked and its company is
// 'active'. ORDER BY id keeps the result (and therefore the ETag the gateway
// sees) stable for an unchanged database state.
const listActivePartnerKeysQuery = `
SELECT encode(k.key_hash, 'hex'), k.id, c.id, c.campus_id
  FROM partner_api_keys k
  JOIN partner_companies c ON c.id = k.company_id
 WHERE k.revoked_at IS NULL
   AND c.status = 'active'
 ORDER BY k.id;
`

// ListActiveKeys returns every usable partner key. The gateway polls this once
// per refresh interval and validates keys in memory, so partner requests never
// reach Identity.
func (r *PartnerKeyRepository) ListActiveKeys(ctx context.Context) ([]ActivePartnerKey, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("partner key repository database pool is nil")
	}

	rows, err := r.db.Query(ctx, listActivePartnerKeysQuery)
	if err != nil {
		return nil, fmt.Errorf("listing active partner keys: %w", err)
	}
	defer rows.Close()

	// Non-nil empty slice so an all-revoked set serialises as `[]`, not `null`.
	keys := make([]ActivePartnerKey, 0)
	for rows.Next() {
		var key ActivePartnerKey
		if err := rows.Scan(&key.KeyHash, &key.KeyID, &key.CompanyID, &key.CampusID); err != nil {
			return nil, fmt.Errorf("reading active partner key: %w", err)
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading active partner keys: %w", err)
	}

	return keys, nil
}
