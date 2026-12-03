// Package service provides functionality for service.
package service

import "context"

type StudentDirectory interface {
	Gender(ctx context.Context, studentID int64) (string, error)
}
