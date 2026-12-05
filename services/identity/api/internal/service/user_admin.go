// Package service implements the core identity business logic.
package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/transcandence/campusplusplus/platform/go/auth"
	"golang.org/x/crypto/bcrypt"

	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
)

// ListUsers returns a page of users for an admin.
func (s *AuthService) ListUsers(ctx context.Context, actorRole model.Role, f model.ListUsersFilter) ([]model.UserAdminView, int, error) {
	if !model.IsAdmin(actorRole) {
		return nil, 0, model.ErrForbidden
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	if f.PageSize > 100 {
		f.PageSize = 100
	}
	if f.Order != "asc" && f.Order != "desc" {
		f.Order = "desc"
	}
	return s.userRepo.ListUsers(ctx, f)
}

// GetUser returns one user for an admin.
func (s *AuthService) GetUser(ctx context.Context, actorRole model.Role, id int64) (*model.UserAdminView, error) {
	if !model.IsAdmin(actorRole) {
		return nil, model.ErrForbidden
	}
	return s.userRepo.FindAdminByID(ctx, id)
}

// FindAdminByID exposes the current DB state of a user for the admin authz
// gate (used to reject stale JWT role claims after demotion/suspension).
func (s *AuthService) FindAdminByID(ctx context.Context, id int64) (*model.UserAdminView, error) {
	return s.userRepo.FindAdminByID(ctx, id)
}

// GetAuthState exposes the current role/status/deleted state of a user for
// per-request authorization (middleware).
func (s *AuthService) GetAuthState(ctx context.Context, id int64) (model.Role, model.Status, bool, error) {
	return s.userRepo.GetAuthState(ctx, id)
}

// CreateUser creates a user with any role (admin only).
func (s *AuthService) CreateUser(ctx context.Context, actorRole model.Role, input model.AdminCreateUserInput) (*model.UserAdminView, error) {
	if !model.IsAdmin(actorRole) {
		return nil, model.ErrForbidden
	}

	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" {
		return nil, model.ErrEmailRequired
	}
	if input.Password == "" {
		return nil, model.ErrInvalidInput
	}
	if !validRoleWorkerCombo(input.Role, input.WorkerRole) {
		return nil, model.ErrInvalidRole
	}

	exists, err := s.userRepo.CheckEmailOrPhoneExists(ctx, &email, input.Phone)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, model.ErrUserAlreadyExists
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	firstName, lastName := splitFullName(input.FullName)
	affiliation := input.Affiliation
	if affiliation == "" {
		affiliation = model.AffiliationUM6P
	}
	status := input.Status
	if status == "" {
		status = model.StatusActive
	}

	newUser := model.User{
		FirstName:    firstName,
		LastName:     lastName,
		Email:        &email,
		PhoneNumber:  input.Phone,
		Gender:       input.Gender,
		PasswordHash: string(hash),
		Affiliation:  affiliation,
		Role:         input.Role,
		WorkerRole:   input.WorkerRole,
		Status:       status,
		CampusID:     input.CampusID,
	}

	eventPayload, err := json.Marshal(map[string]any{
		"email": email,
		"role":  string(input.Role),
	})
	if err != nil {
		return nil, err
	}

	userID, err := s.userRepo.CreateUserWithOutbox(ctx, newUser, eventPayload)
	if err != nil {
		return nil, err
	}
	return s.userRepo.FindAdminByID(ctx, userID)
}

// UpdateUser applies a partial admin update, enforcing self-protection and the
// last-admin invariant, and normalizing the role↔workerRole invariant.
func (s *AuthService) UpdateUser(ctx context.Context, actorID int64, actorRole model.Role, targetID int64, input model.AdminUpdateUserInput) (*model.UserAdminView, error) {
	if !model.IsAdmin(actorRole) {
		return nil, model.ErrForbidden
	}

	current, err := s.userRepo.FindAdminByID(ctx, targetID)
	if err != nil {
		return nil, err
	}
	input, err = normalizeWorkerRole(current, input)
	if err != nil {
		return nil, err
	}

	guard := func(target *model.User, otherActiveAdmins int) error {
		if target.ID == actorID {
			if input.Role != nil && *input.Role != target.Role {
				return model.ErrCannotModifySelf
			}
			if input.Status != nil && *input.Status != target.Status {
				return model.ErrCannotModifySelf
			}
		}
		newRole := target.Role
		if input.Role != nil {
			newRole = *input.Role
		}
		newStatus := target.Status
		if input.Status != nil {
			newStatus = *input.Status
		}
		if target.Role == model.RoleAdmin && target.Status == model.StatusActive &&
			(newRole != model.RoleAdmin || newStatus != model.StatusActive) && otherActiveAdmins == 0 {
			return model.ErrLastAdmin
		}
		return nil
	}

	view, err := s.userRepo.UpdateUserByAdmin(ctx, targetID, input, guard)
	if err != nil {
		return nil, err
	}

	if input.Status != nil && *input.Status == model.StatusSuspended {
		_ = s.sessionRepo.RevokeAllByUserID(ctx, targetID) // best-effort
	}
	return view, nil
}

// DeleteUser soft-deletes a user and revokes their sessions.
func (s *AuthService) DeleteUser(ctx context.Context, actorID int64, actorRole model.Role, targetID int64) error {
	if !model.IsAdmin(actorRole) {
		return model.ErrForbidden
	}
	guard := func(target *model.User, otherActiveAdmins int) error {
		if target.ID == actorID {
			return model.ErrCannotModifySelf
		}
		if target.Role == model.RoleAdmin && target.Status == model.StatusActive && otherActiveAdmins == 0 {
			return model.ErrLastAdmin
		}
		return nil
	}
	deleted, err := s.userRepo.SoftDeleteUser(ctx, targetID, guard)
	if err != nil {
		return err
	}
	if !deleted {
		return model.ErrUserNotFound
	}
	_ = s.sessionRepo.RevokeAllByUserID(ctx, targetID) // best-effort
	return nil
}

// normalizeWorkerRole enforces the role↔workerRole invariant for an update.
func normalizeWorkerRole(current *model.UserAdminView, input model.AdminUpdateUserInput) (model.AdminUpdateUserInput, error) {
	newRole := current.Role
	if input.Role != nil {
		newRole = *input.Role
	}
	if newRole == model.RoleWorker {
		if input.WorkerRoleSet {
			if input.WorkerRole == nil || !input.WorkerRole.Valid() {
				return input, model.ErrInvalidRole
			}
		} else if current.WorkerRole == nil || !current.WorkerRole.Valid() {
			return input, model.ErrInvalidRole
		}
		return input, nil
	}
	// non-worker: workerRole must end up nil
	if input.WorkerRoleSet && input.WorkerRole != nil {
		return input, model.ErrInvalidRole
	}
	if current.WorkerRole != nil {
		input.WorkerRoleSet = true
		input.WorkerRole = nil
	}
	return input, nil
}

// validRoleWorkerCombo reports whether role and workerRole are consistent.
func validRoleWorkerCombo(role model.Role, wr *auth.WorkerRole) bool {
	if role == model.RoleWorker {
		return wr != nil && wr.Valid()
	}
	return wr == nil
}
