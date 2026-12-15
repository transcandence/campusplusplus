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

type IdentityDirectory interface {
	Lookup(ctx context.Context, userID int64) (*model.DirectoryUser, error)
}

type CleaningRepository interface {
	CreateFromActiveStay(ctx context.Context, studentID int64, scheduledDate time.Time, slot model.CleaningSlot, isoYear, isoWeek int) (*model.CleaningRequest, error)
	ListRequestsByStudent(ctx context.Context, studentID int64) ([]model.CleaningRequest, error)
	ListShiftsByOperator(ctx context.Context, operatorID int64, shiftDate time.Time) ([]model.CleaningShift, error)
	ListShiftsForCampus(ctx context.Context, campusID int64, filter model.CleaningShiftFilter) ([]model.CleaningShift, error)
	ListPartnerShifts(ctx context.Context, companyID int64, shiftDate time.Time, operatorID *int64) ([]model.CleaningShift, error)
	GetShiftForCampus(ctx context.Context, shiftID, campusID int64) (*model.CleaningShift, error)
	SetShiftOperator(ctx context.Context, shiftID, campusID int64, operatorID, partnerCompanyID *int64) (*model.CleaningShift, error)
	ListTasksForOperator(ctx context.Context, operatorID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	ListTasksForSupervisor(ctx context.Context, campusID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	StartTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	CompleteTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	SkipTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	RejectRequest(ctx context.Context, requestID int64, reason string, rejectedBy *int64) (*model.CleaningRequest, error)
}

type CleaningService struct {
	repo                  CleaningRepository
	directory             IdentityDirectory
	loc                   *time.Location
	now                   func() time.Time
	bookingStartMin       int
	bookingEndMin         int
	bookingDateOffsetDays int
}

type CleaningOption func(*CleaningService)

func WithBookingWindow(startMin, endMin int) CleaningOption {
	return func(s *CleaningService) {
		s.bookingStartMin = startMin
		s.bookingEndMin = endMin
	}
}

func WithBookingDateOffsetDays(days int) CleaningOption {
	return func(s *CleaningService) {
		s.bookingDateOffsetDays = days
	}
}

func NewCleaningService(repo CleaningRepository, directory IdentityDirectory, loc *time.Location, opts ...CleaningOption) *CleaningService {
	if loc == nil {
		loc = time.UTC
	}
	s := &CleaningService{
		repo:                  repo,
		directory:             directory,
		loc:                   loc,
		now:                   time.Now,
		bookingStartMin:       20 * 60,
		bookingEndMin:         23*60 + 59,
		bookingDateOffsetDays: 1,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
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
	if date.Weekday() == time.Sunday {
		return nil, model.ErrSundayNoLiving
	}

	isoYear, isoWeek := date.ISOWeek()
	return s.repo.CreateFromActiveStay(ctx, studentID, date, slot, isoYear, isoWeek)
}

func (s *CleaningService) resolveScheduledDate(input *time.Time) (time.Time, error) {
	now := s.now().In(s.loc)

	nowMinutes := now.Hour()*60 + now.Minute()
	if nowMinutes < s.bookingStartMin || nowMinutes > s.bookingEndMin {
		return time.Time{}, model.ErrOutsideBookingWindow
	}

	ty, tm, td := now.Date()
	target := time.Date(ty, tm, td+s.bookingDateOffsetDays, 0, 0, 0, 0, time.UTC)

	if input == nil {
		return target, nil
	}

	y, m, d := input.UTC().Date()
	requested := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if !requested.Equal(target) {
		return time.Time{}, model.ErrNotTomorrow
	}
	return requested, nil
}

func (s *CleaningService) ListCleaningRequests(ctx context.Context, studentID int64) ([]model.CleaningRequest, error) {
	return s.repo.ListRequestsByStudent(ctx, studentID)
}

func (s *CleaningService) ListShiftsForCampus(
	ctx context.Context,
	acct model.Account,
	filter model.CleaningShiftFilter,
) ([]model.CleaningShift, error) {
	if !acct.IsHousingManager() && !acct.IsHousekeeperSupervisor() {
		return nil, model.Forbidden("housekeeper supervisor or housing manager only")
	}
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}
	if filter.Date == nil {
		today := s.today()
		filter.Date = &today
	}
	return s.repo.ListShiftsForCampus(ctx, acct.CampusID, filter)
}

func (s *CleaningService) AssignShiftOperator(
	ctx context.Context,
	acct model.Account,
	shiftID, operatorID int64,
) (*model.CleaningShift, error) {
	if !acct.IsHousekeeperSupervisor() {
		return nil, model.Forbidden("housekeeper supervisor only")
	}
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}
	if operatorID <= 0 {
		return nil, model.Invalid("operatorId", "invalid_operator_id", "operatorId must be positive")
	}

	shift, err := s.repo.GetShiftForCampus(ctx, shiftID, acct.CampusID)
	if err != nil {
		return nil, err
	}
	if shift.Status != model.CleaningShiftStatusPlanned {
		return nil, model.ErrInvalidShiftTransition
	}
	if s.directory == nil {
		return nil, model.ErrDirectoryMisconfigured
	}

	user, err := s.directory.Lookup(ctx, operatorID)
	if err != nil {
		if errors.Is(err, model.ErrStudentNotFound) {
			return nil, model.ErrShiftOperatorNotFound
		}
		return nil, err
	}

	switch {
	case user.ID <= 0:
		return nil, model.ErrShiftOperatorNotFound
	case user.Role != "worker" || user.WorkerRole != string(auth.WorkerRoleHousekeeperOperator):
		return nil, model.ErrShiftOperatorNotOperator
	case user.Status != "active":
		return nil, model.ErrShiftOperatorInactive
	case user.CampusID != shift.CampusID:
		return nil, model.ErrShiftOperatorCampusMismatch
	}

	return s.repo.SetShiftOperator(ctx, shiftID, acct.CampusID, &operatorID, user.PartnerCompanyID)
}

func (s *CleaningService) UnassignShiftOperator(
	ctx context.Context,
	acct model.Account,
	shiftID int64,
) (*model.CleaningShift, error) {
	if !acct.IsHousekeeperSupervisor() {
		return nil, model.Forbidden("housekeeper supervisor only")
	}
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}

	shift, err := s.repo.GetShiftForCampus(ctx, shiftID, acct.CampusID)
	if err != nil {
		return nil, err
	}
	if shift.Status != model.CleaningShiftStatusPlanned {
		return nil, model.ErrInvalidShiftTransition
	}

	return s.repo.SetShiftOperator(ctx, shiftID, acct.CampusID, nil, nil)
}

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
	if !acct.IsHousekeeperSupervisor() && !acct.IsHousingManager() {
		return nil, model.Forbidden("housekeeper supervisor or housing manager only")
	}
	return s.repo.ListTasksForSupervisor(ctx, acct.CampusID, filter)
}

func (s *CleaningService) StartTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error) {
	return s.repo.StartTask(ctx, taskID, operatorID)
}

func (s *CleaningService) CompleteTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error) {
	return s.repo.CompleteTask(ctx, taskID, operatorID)
}

func (s *CleaningService) SkipTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error) {
	return s.repo.SkipTask(ctx, taskID, operatorID)
}

func (s *CleaningService) today() time.Time {
	now := s.now().In(s.loc)
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
