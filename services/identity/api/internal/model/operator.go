// Package model provides functionality for model.
package model

import (
	"errors"
	"time"
)

// PartnerContext is the tenant the gateway resolved from the caller's API
// key. The gateway is the only component that validates partner keys; the
// service trusts these values and never reads X-API-Key itself.
type PartnerContext struct {
	CompanyID int64
	CampusID  int64
	KeyID     int64
}

// PartnerErrors surfaced by the partner operator service.
var (
	ErrOperatorEmailConflict = errors.New("operator email already in use")
	ErrOperatorNotFound      = errors.New("operator not found")
	ErrOperatorInvalid       = errors.New("invalid operator input")
)

// OperatorCreateInput is the validated payload for onboarding an operator.
type OperatorCreateInput struct {
	FirstName string
	LastName  string
	Email     string
	Password  string
	Phone     *string
}

// OperatorUpdateInput is the validated payload for updating an operator. PUT is
// a full replace: a nil Phone clears the phone number, and a nil Password keeps
// the current password.
type OperatorUpdateInput struct {
	FirstName string
	LastName  string
	Email     string
	Phone     *string
	Password  *string
}

// Operator is the partner-facing representation of a roster operator.
type Operator struct {
	ID        int64
	FirstName string
	LastName  string
	Email     string
	Phone     *string
	Status    Status
	CreatedAt time.Time
}
