// Package service contains the housing business rules. It depends on narrow
// repository interfaces so it can be tested without a database.
package service

import (
	"context"
	"time"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

// CleaningRepository is the persistence subset needed by the cleaning use
// cases. The concrete repository.CleaningRepository satisfies it.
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
	ListTasksForOperator(ctx context.Context, operatorID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	ListTasksForSupervisor(ctx context.Context, campusID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	StartTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	CompleteTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	AssignHousekeeper(ctx context.Context, userID, residenceID int64) (*model.HousekeeperAssignment, error)
}

// CleaningService implements the cleaning use cases.
type CleaningService struct {
	repo CleaningRepository
	loc  *time.Location
	now  func() time.Time
}

// NewCleaningService builds the service. loc is the civil timezone used to
// resolve "today" and "tomorrow" (Africa/Casablanca in production). It is
// injected so tests are deterministic.
func NewCleaningService(repo CleaningRepository, loc *time.Location) *CleaningService {
	if loc == nil {
		loc = time.UTC
	}
	return &CleaningService{
		repo: repo,
		loc:  loc,
		now:  time.Now,
	}
}

// CreateCleaningRequest validates the slot, resolves the scheduled date to
// strictly tomorrow (defaulting when omitted), computes the ISO year/week and
// delegates the atomic insert to the repository.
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

// resolveScheduledDate returns the scheduled civil date at UTC midnight.
//
// If input is nil, it returns tomorrow in s.loc. If input is provided, only
// that same civil date is accepted; everything else (today, yesterday, next
// week, …) is ErrNotTomorrow.
func (s *CleaningService) resolveScheduledDate(input *time.Time) (time.Time, error) {
	now := s.now().In(s.loc)

	// Build the civil date from local Y/M/D. Using UTC for the result keeps
	// the value a pure date and avoids any DST/session-timezone shift.
	ty, tm, td := now.Date()
	tomorrow := time.Date(ty, tm, td+1, 0, 0, 0, 0, time.UTC)

	if input == nil {
		return tomorrow, nil
	}

	// input is a civil date (oapi-codegen Date is UTC midnight). Read its
	// calendar fields, not its instant, then compare civil dates.
	y, m, d := input.UTC().Date()
	requested := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if !requested.Equal(tomorrow) {
		return time.Time{}, model.ErrNotTomorrow
	}
	return requested, nil
}

// ListCleaningRequests returns the caller's cleaning requests.
func (s *CleaningService) ListCleaningRequests(ctx context.Context, studentID int64) ([]model.CleaningRequest, error) {
	return s.repo.ListRequestsByStudent(ctx, studentID)
}

// ListShiftsForOperator returns an operator's shifts for a civil date,
// defaulting to today in the service timezone when date is nil.
func (s *CleaningService) ListShiftsForOperator(ctx context.Context, operatorID int64, date *time.Time) ([]model.CleaningShift, error) {
	shiftDate := s.today()
	if date != nil {
		y, m, d := date.UTC().Date()
		shiftDate = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return s.repo.ListShiftsByOperator(ctx, operatorID, shiftDate)
}

// ListTasksForOperator is the operator-scoped task list.
func (s *CleaningService) ListTasksForOperator(ctx context.Context, operatorID int64, filter model.TaskFilter) ([]model.CleaningTask, error) {
	return s.repo.ListTasksForOperator(ctx, operatorID, filter)
}

// ListTasksForSupervisor is the campus-scoped task list.
func (s *CleaningService) ListTasksForSupervisor(ctx context.Context, campusID int64, filter model.TaskFilter) ([]model.CleaningTask, error) {
	return s.repo.ListTasksForSupervisor(ctx, campusID, filter)
}

// StartTask transitions a task pending -> in_progress on behalf of operatorID.
func (s *CleaningService) StartTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error) {
	return s.repo.StartTask(ctx, taskID, operatorID)
}

// CompleteTask transitions a task in_progress -> done on behalf of operatorID.
func (s *CleaningService) CompleteTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error) {
	return s.repo.CompleteTask(ctx, taskID, operatorID)
}

// AssignHousekeeper binds an operator to a residence.
func (s *CleaningService) AssignHousekeeper(ctx context.Context, userID, residenceID int64) (*model.HousekeeperAssignment, error) {
	return s.repo.AssignHousekeeper(ctx, userID, residenceID)
}

// today returns the current civil date in s.loc, at UTC midnight.
func (s *CleaningService) today() time.Time {
	now := s.now().In(s.loc)
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
