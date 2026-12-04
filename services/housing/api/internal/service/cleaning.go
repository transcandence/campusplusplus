// Package service contains the housing business rules. It depends on narrow
// repository interfaces so it can be tested without a database.
package service

import (
	"context"
	"errors"
	"time"

	"github.com/transcandence/campusplusplus/platform/go/auth"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

// IdentityDirectory is the narrow Identity dependency needed to validate a
// housekeeper assignment target. Defined here (consumer side) so tests can
// provide a fake without a gRPC connection.
type IdentityDirectory interface {
	Lookup(ctx context.Context, userID int64) (*model.DirectoryUser, error)
}

type CleaningRepository interface {
	CreateFromActiveStay(
		ctx context.Context,
		studentID int64,
		scheduledDate time.Time,
		slot model.CleaningSlot,
		isoYear, isoWeek int,
	) (*model.CleaningRequest, error)
	ListRequestsByStudent(ctx context.Context, studentID int64) ([]model.CleaningRequest, error)
	ListShiftsByOperator(ctx context.Context, operatorID int64, shiftDate time.Time) ([]model.CleaningShift, error)
	ListPartnerShifts(ctx context.Context, companyID int64, shiftDate time.Time, operatorID *int64) ([]model.CleaningShift, error)
	ListTasksForOperator(ctx context.Context, operatorID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	ListTasksForSupervisor(ctx context.Context, campusID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	StartTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	CompleteTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	AssignHousekeeper(ctx context.Context, userID, residenceID int64) (*model.HousekeeperAssignment, error)
	ResidenceCampus(ctx context.Context, residenceID int64) (int64, error)
	RejectRequest(ctx context.Context, requestID int64, reason string, rejectedBy *int64) (*model.CleaningRequest, error)
}

type CleaningService struct {
	repo      CleaningRepository
	directory IdentityDirectory
	loc       *time.Location
	now       func() time.Time
}

func NewCleaningService(repo CleaningRepository, directory IdentityDirectory, loc *time.Location) *CleaningService {
	if loc == nil {
		loc = time.UTC
	}
	return &CleaningService{
		repo:      repo,
		directory: directory,
		loc:       loc,
		now:       time.Now,
	}
}

func (s *CleaningService) CreateCleaningRequest(
	ctx context.Context,
	studentID int64,
	scheduledDate *time.Time,
	slot model.CleaningSlot,
) (*model.CleaningRequest, error) {
	if !slot.Valid() {
		return nil, model.ErrInvalidSlot
	}

	date, err := s.resolveScheduledDate(scheduledDate)
	if err != nil {
		return nil, err
	}

	isoYear, isoWeek := date.ISOWeek()
	return s.repo.CreateFromActiveStay(ctx, studentID, date, slot, isoYear, isoWeek)
}

func (s *CleaningService) resolveScheduledDate(input *time.Time) (time.Time, error) {
	now := s.now().In(s.loc)

	ty, tm, td := now.Date()
	tomorrow := time.Date(ty, tm, td+1, 0, 0, 0, 0, time.UTC)

	if input == nil {
		return tomorrow, nil
	}

	y, m, d := input.UTC().Date()
	requested := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if !requested.Equal(tomorrow) {
		return time.Time{}, model.ErrNotTomorrow
	}
	return requested, nil
}

func (s *CleaningService) ListCleaningRequests(ctx context.Context, studentID int64) ([]model.CleaningRequest, error) {
	return s.repo.ListRequestsByStudent(ctx, studentID)
}

// Reject is the internal entry point used by the cleaning scheduler when a
// pending request cannot be accepted. It is not exposed over HTTP: rejected
// requests release the unit's weekly quota so the student can book again on a
// later day. Only pending requests can be rejected.
func (s *CleaningService) Reject(
	ctx context.Context,
	requestID int64,
	reason string,
	rejectedBy *int64,
) (*model.CleaningRequest, error) {
	if !model.IsValidRejectionReason(reason) {
		return nil, model.Invalid("reason", "invalid_rejection_reason", "unknown rejection reason")
	}
	return s.repo.RejectRequest(ctx, requestID, reason, rejectedBy)
}

func (s *CleaningService) ListShiftsForOperator(ctx context.Context, operatorID int64, date *time.Time) ([]model.CleaningShift, error) {
	shiftDate := s.today()
	if date != nil {
		y, m, d := date.UTC().Date()
		shiftDate = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return s.repo.ListShiftsByOperator(ctx, operatorID, shiftDate)
}

func (s *CleaningService) ListPartnerShifts(
	ctx context.Context,
	companyID int64,
	date *time.Time,
	operatorID *int64,
) ([]model.CleaningShift, error) {
	shiftDate := s.today()
	if date != nil {
		y, m, d := date.UTC().Date()
		shiftDate = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return s.repo.ListPartnerShifts(ctx, companyID, shiftDate, operatorID)
}

func (s *CleaningService) ListTasksForOperator(ctx context.Context, operatorID int64, filter model.TaskFilter) ([]model.CleaningTask, error) {
	return s.repo.ListTasksForOperator(ctx, operatorID, filter)
}

func (s *CleaningService) ListTasksForSupervisor(
	ctx context.Context,
	acct model.Account,
	filter model.TaskFilter,
) ([]model.CleaningTask, error) {
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}
	if !acct.IsHousekeeperSupervisor() {
		return nil, model.Forbidden("housekeeper supervisor only")
	}
	return s.repo.ListTasksForSupervisor(ctx, acct.CampusID, filter)
}

func (s *CleaningService) StartTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error) {
	return s.repo.StartTask(ctx, taskID, operatorID)
}

func (s *CleaningService) CompleteTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error) {
	return s.repo.CompleteTask(ctx, taskID, operatorID)
}

// AssignHousekeeper validates the target against the Identity directory
// before writing the assignment. The manager can only assign inside their own
// campus, and the target must be an active housekeeper_operator on the same
// campus as the residence.
func (s *CleaningService) AssignHousekeeper(
	ctx context.Context,
	acct model.Account,
	userID, residenceID int64,
) (*model.HousekeeperAssignment, error) {
	if !acct.IsHousingManager() {
		return nil, model.Forbidden("housing manager only")
	}
	// A zero campus disables every campus filter (see the other housing
	// services); refuse it explicitly for assignments.
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}
	if s.directory == nil {
		return nil, model.ErrDirectoryMisconfigured
	}

	// Resolve the residence first: it scopes the manager and avoids probing
	// users that belong to another campus.
	residenceCampusID, err := s.repo.ResidenceCampus(ctx, residenceID)
	if err != nil {
		return nil, err
	}
	if residenceCampusID != acct.CampusID {
		return nil, model.ErrAssignmentResidenceForbidden
	}

	user, err := s.directory.Lookup(ctx, userID)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrStudentNotFound):
			return nil, model.ErrAssignmentUserNotFound
		case errors.Is(err, model.ErrDirectoryMisconfigured), errors.Is(err, model.ErrDirectoryUnavailable):
			return nil, err
		default:
			return nil, err
		}
	}

	switch {
	case user.ID <= 0:
		return nil, model.ErrAssignmentUserNotFound
	case user.Role != "worker" || user.WorkerRole != string(auth.WorkerRoleHousekeeperOperator):
		return nil, model.ErrAssignmentUserNotOperator
	case user.Status != "active":
		return nil, model.ErrAssignmentUserInactive
	case user.CampusID != residenceCampusID:
		return nil, model.ErrAssignmentCampusMismatch
	}

	return s.repo.AssignHousekeeper(ctx, userID, residenceID)
}

func (s *CleaningService) today() time.Time {
	now := s.now().In(s.loc)
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
