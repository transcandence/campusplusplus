// Package service implements the core identity business logic, including
// user authentication, session management, and JWT token issuance.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/transcandence/campusplusplus/platform/go/auth"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
)

// PartnerOperatorRepository is the persistence the partner operator service
// needs. *repository.PartnerOperatorRepository implements it.
type PartnerOperatorRepository interface {
	CreateOperatorWithOutbox(ctx context.Context, companyID int64, user model.User, eventPayload []byte) (int64, time.Time, error)
	FindOperator(ctx context.Context, companyID, userID int64) (*model.Operator, error)
	ListByCompany(ctx context.Context, companyID int64) ([]model.Operator, error)
	UpdateOperator(ctx context.Context, companyID, userID int64, input model.OperatorUpdateInput, passwordHash *string, revokeSessions bool) (*model.Operator, error)
	OffboardOperator(ctx context.Context, companyID, userID int64) error
}

// PartnerService onboards and manages the operators of a cleaning company. The
// tenant comes from the gateway (see model.PartnerContext); nothing here trusts
// client-supplied identity.
type PartnerService struct {
	repo PartnerOperatorRepository
}

func NewPartnerService(repo PartnerOperatorRepository) *PartnerService {
	return &PartnerService{repo: repo}
}

// CreateOperator provisions a worker (housekeeper_operator) account scoped to
// the partner's company and campus, and adds it to the roster.
func (s *PartnerService) CreateOperator(ctx context.Context, tenant model.PartnerContext, input model.OperatorCreateInput) (*model.Operator, error) {
	if tenant.CompanyID <= 0 || tenant.CampusID <= 0 {
		return nil, fmt.Errorf("%w: missing partner tenant", model.ErrOperatorInvalid)
	}

	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		return nil, fmt.Errorf("hashing operator password: %w", err)
	}

	workerRole := auth.WorkerRoleHousekeeperOperator
	user := model.User{
		FirstName:    input.FirstName,
		LastName:     input.LastName,
		Email:        &input.Email,
		PhoneNumber:  input.Phone,
		PasswordHash: hash,
		Affiliation:  model.AffiliationUM6P,
		Role:         model.RoleWorker,
		WorkerRole:   &workerRole,
		Status:       model.StatusActive,
		CampusID:     tenant.CampusID,
	}

	eventPayload, err := json.Marshal(map[string]any{
		"firstName": input.FirstName,
		"lastName":  input.LastName,
		"email":     input.Email,
		"companyId": tenant.CompanyID,
		"campusId":  tenant.CampusID,
	})
	if err != nil {
		return nil, fmt.Errorf("encoding operator event: %w", err)
	}

	userID, createdAt, err := s.repo.CreateOperatorWithOutbox(ctx, tenant.CompanyID, user, eventPayload)
	if err != nil {
		if errors.Is(err, model.ErrUserAlreadyExists) {
			return nil, model.ErrOperatorEmailConflict
		}
		return nil, err
	}

	return &model.Operator{
		ID:        userID,
		FirstName: input.FirstName,
		LastName:  input.LastName,
		Email:     input.Email,
		Phone:     input.Phone,
		Status:    model.StatusActive,
		CreatedAt: createdAt,
	}, nil
}

// ListOperators returns the company's active roster.
func (s *PartnerService) ListOperators(ctx context.Context, tenant model.PartnerContext) ([]model.Operator, error) {
	if tenant.CompanyID <= 0 {
		return nil, fmt.Errorf("%w: missing partner tenant", model.ErrOperatorInvalid)
	}
	return s.repo.ListByCompany(ctx, tenant.CompanyID)
}

// UpdateOperator replaces an operator's profile. A non-nil input.Password
// rotates the password and revokes the operator's active sessions.
func (s *PartnerService) UpdateOperator(ctx context.Context, tenant model.PartnerContext, operatorID int64, input model.OperatorUpdateInput) (*model.Operator, error) {
	if tenant.CompanyID <= 0 {
		return nil, fmt.Errorf("%w: missing partner tenant", model.ErrOperatorInvalid)
	}
	if operatorID <= 0 {
		return nil, model.ErrOperatorNotFound
	}

	var hash *string
	if input.Password != nil {
		h, err := auth.HashPassword(*input.Password)
		if err != nil {
			return nil, fmt.Errorf("hashing operator password: %w", err)
		}
		hash = &h
	}

	op, err := s.repo.UpdateOperator(ctx, tenant.CompanyID, operatorID, input, hash, hash != nil)
	if err != nil {
		if errors.Is(err, model.ErrUserAlreadyExists) {
			return nil, model.ErrOperatorEmailConflict
		}
		return nil, err
	}
	return op, nil
}

// OffboardOperator removes an operator from the roster. Unknown, already
// offboarded, and other tenants' operators are a no-op.
func (s *PartnerService) OffboardOperator(ctx context.Context, tenant model.PartnerContext, operatorID int64) error {
	if tenant.CompanyID <= 0 {
		return fmt.Errorf("%w: missing partner tenant", model.ErrOperatorInvalid)
	}
	if operatorID <= 0 {
		return nil
	}
	return s.repo.OffboardOperator(ctx, tenant.CompanyID, operatorID)
}
