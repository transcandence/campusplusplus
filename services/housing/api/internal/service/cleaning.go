// Package service contains the housing business rules. It depends on narrow
// repository interfaces so it can be tested without a database.
package service

import (
	"context"
	"time"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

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
}

type CleaningService struct {
	repo CleaningRepository
	loc  *time.Location
	now  func() time.Time
}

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

func (s *CleaningService) ListTasksForSupervisor(ctx context.Context, campusID int64, filter model.TaskFilter) ([]model.CleaningTask, error) {
	return s.repo.ListTasksForSupervisor(ctx, campusID, filter)
}

func (s *CleaningService) StartTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error) {
	return s.repo.StartTask(ctx, taskID, operatorID)
}

func (s *CleaningService) CompleteTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error) {
	return s.repo.CompleteTask(ctx, taskID, operatorID)
}

func (s *CleaningService) AssignHousekeeper(ctx context.Context, userID, residenceID int64) (*model.HousekeeperAssignment, error) {
	return s.repo.AssignHousekeeper(ctx, userID, residenceID)
}

func (s *CleaningService) today() time.Time {
	now := s.now().In(s.loc)
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
