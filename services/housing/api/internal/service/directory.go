// Package service provides functionality for service.
package service

import (
	"context"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

type StudentDirectory interface {
	Lookup(ctx context.Context, userID int64) (*model.DirectoryUser, error)
	LookupByEmail(ctx context.Context, email string) (*model.DirectoryUserProfile, error)
}
