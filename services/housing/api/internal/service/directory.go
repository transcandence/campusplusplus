// Package service provides functionality for service.
package service

import (
	"context"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

// StudentDirectory is the narrow Identity dependency used to validate a
// student before a stay is created or checked in. Defined on the consumer
// side so tests can provide a fake without a gRPC connection.
type StudentDirectory interface {
	Lookup(ctx context.Context, userID int64) (*model.DirectoryUser, error)
<<<<<<< HEAD
	LookupByEmail(ctx context.Context, email string) (*model.DirectoryUserProfile, error)
=======
>>>>>>> 783aab3 (Stay creation && student validation : fixed (see docs/domain-model.md))
}
