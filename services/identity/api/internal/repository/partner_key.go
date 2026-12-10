package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrPartnerKeyNotFound = errors.New("partner key not found")

type IntrospectedPartnerKey struct {
	KeyID     int64
	CompanyID int64
	CampusID  int64
}

type PartnerKeyRepository struct {
	db *pgxpool.Pool
}

func NewPartnerKeyRepository(db *pgxpool.Pool) *PartnerKeyRepository {
	return &PartnerKeyRepository{db: db}
}

const introspectPartnerKeyQuery = `
UPDATE partner_api_keys k
   SET last_used_at = now()
  FROM partner_companies c
 WHERE k.company_id = c.id
   AND k.key_hash = $1
   AND k.revoked_at IS NULL
   AND c.status = 'active'
RETURNING k.id, c.id, c.campus_id;
`

// IntrospectByHash validates a 32-byte SHA-256 key hash against active keys and
// active partner companies, updating last_used_at in a single database round trip.
func (r *PartnerKeyRepository) IntrospectByHash(ctx context.Context, keyHash []byte) (IntrospectedPartnerKey, error) {
	if r == nil || r.db == nil {
		return IntrospectedPartnerKey{}, fmt.Errorf("partner key repository database pool is nil")
	}

	var result IntrospectedPartnerKey
	err := r.db.QueryRow(ctx, introspectPartnerKeyQuery, keyHash).Scan(
		&result.KeyID,
		&result.CompanyID,
		&result.CampusID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return IntrospectedPartnerKey{}, ErrPartnerKeyNotFound
		}
		return IntrospectedPartnerKey{}, fmt.Errorf("introspecting partner key: %w", err)
	}

	return result, nil
}