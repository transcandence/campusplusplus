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
	ListRequestsForCampus(ctx context.Context, campusID int64, filter model.CleaningRequestFilter) ([]model.CleaningRequest, error)
	ListShiftsByOperator(ctx context.Context, operatorID int64, shiftDate time.Time) ([]model.CleaningShift, error)
	ListShiftsForCampus(ctx context.Context, campusID int64, filter model.CleaningShiftFilter) ([]model.CleaningShift, error)
	ListPartnerShifts(ctx context.Context, companyID int64, shiftDate time.Time, operatorID *int64) ([]model.CleaningShift, error)
	GetShiftForCampus(ctx context.Context, shiftID, campusID int64) (*model.CleaningShift, error)
	SetShiftOperator(ctx context.Context, shiftID, campusID int64, operatorID *int64) (*model.CleaningShift, error)
	ListTasksForOperator(ctx context.Context, operatorID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	ListTasksForSupervisor(ctx context.Context, campusID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	StartTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	CompleteTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	SkipTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	AssignHousekeeper(ctx context.Context, userID, residenceID int64, partnerCompanyID *int64) (*model.HousekeeperAssignment, error)
	ListHousekeeperAssignments(ctx context.Context, campusID int64, residenceID *int64) ([]model.HousekeeperAssignment, error)
	DeleteHousekeeperAssignment(ctx context.Context, assignmentID, campusID int64) error
	ResidenceCampus(ctx context.Context, residenceID int64) (int64, error)
	RejectRequest(ctx context.Context, requestID int64, reason string, rejectedBy *int64) (*model.CleaningRequest, error)
}

type CleaningService struct {
	repo      CleaningRepository
	directory IdentityDirectory
	loc       *time.Location
	now       func() time.Time

	// demoBookForToday compresses the booking calendar: a request targets today
	// instead of tomorrow and the 20:00-23:59 window is bypassed. demoAllowSunday
	// also lifts the common-only Sunday rule. Both are demo-only and must never
	// be enabled with ENV=prod (enforced by config.Load).
	demoBookForToday bool
	demoAllowSunday  bool
}

// CleaningOption customises the service. Options are used by the demo mode and
// keep the production constructor call sites unchanged.
type CleaningOption func(*CleaningService)

// WithDemoRules enables the demo calendar rules. It is a no-op in production
// because config.Load refuses demo flags when ENV=prod.
func WithDemoRules(bookForToday, allowSunday bool) CleaningOption {
	return func(s *CleaningService) {
		s.demoBookForToday = bookForToday
		s.demoAllowSunday = allowSunday
	}
}

func NewCleaningService(repo CleaningRepository, directory IdentityDirectory, loc *time.Location, opts ...CleaningOption) *CleaningService {
	if loc == nil {
		loc = time.UTC
	}
	s := &CleaningService{
		repo:      repo,
		directory: directory,
		loc:       loc,
		now:       time.Now,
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
	if date.Weekday() == time.Sunday && !s.demoAllowSunday {
		return nil, model.ErrSundayNoLiving
	}

	isoYear, isoWeek := date.ISOWeek()
	return s.repo.CreateFromActiveStay(ctx, studentID, date, slot, isoYear, isoWeek)
}

func (s *CleaningService) resolveScheduledDate(input *time.Time) (time.Time, error) {
	now := s.now().In(s.loc)

	// Demo mode: the defence needs an immediate, visible flow. Booking targets
	// today and ignores the 20:00-23:59 window. The algorithm and every other
	// business rule are unchanged.
	if s.demoBookForToday {
		y, m, d := now.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), nil
	}

	// The booking window is 20:00-23:59 local time. Keeping it before
	// midnight means the target date is always tomorrow, with no ambiguous
	// "today" case in the early morning.
	if now.Hour() < 20 {
		return time.Time{}, model.ErrOutsideBookingWindow
	}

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

// ListCleaningRequestsForCampus is the supervisor/manager request view.
func (s *CleaningService) ListCleaningRequestsForCampus(
	ctx context.Context,
	acct model.Account,
	filter model.CleaningRequestFilter,
) ([]model.CleaningRequest, error) {
	if !acct.IsHousingManager() && !acct.IsHousekeeperSupervisor() {
		return nil, model.Forbidden("housekeeper supervisor or housing manager only")
	}
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}
	return s.repo.ListRequestsForCampus(ctx, acct.CampusID, filter)
}

// ListShiftsForCampus is the supervisor/manager shift view.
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

// AssignShiftOperator assigns (or reassigns) an operator to a planned shift.
// Only a housekeeper supervisor can do it, inside their own campus. The target
// must be an active housekeeper_operator from the shift's campus, validated
// against the Identity directory.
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

	return s.repo.SetShiftOperator(ctx, shiftID, acct.CampusID, &operatorID)
}

// UnassignShiftOperator clears the operator of a planned shift. The shift and
// its tasks are kept; they can be picked up again by a later assignment.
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

	return s.repo.SetShiftOperator(ctx, shiftID, acct.CampusID, nil)
}

// ListHousekeeperAssignments is readable by supervisors and managers.
func (s *CleaningService) ListHousekeeperAssignments(
	ctx context.Context,
	acct model.Account,
	residenceID *int64,
) ([]model.HousekeeperAssignment, error) {
	if !acct.IsHousingManager() && !acct.IsHousekeeperSupervisor() {
		return nil, model.Forbidden("housekeeper supervisor or housing manager only")
	}
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}
	return s.repo.ListHousekeeperAssignments(ctx, acct.CampusID, residenceID)
}

// DeleteHousekeeperAssignment is a housing manager operation.
func (s *CleaningService) DeleteHousekeeperAssignment(
	ctx context.Context,
	acct model.Account,
	assignmentID int64,
) error {
	if !acct.IsHousingManager() {
		return model.Forbidden("housing manager only")
	}
	if err := acct.RequireCampus(); err != nil {
		return err
	}
	return s.repo.DeleteHousekeeperAssignment(ctx, assignmentID, acct.CampusID)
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

	return s.repo.AssignHousekeeper(ctx, userID, residenceID, user.PartnerCompanyID)
}

func (s *CleaningService) today() time.Time {
	now := s.now().In(s.loc)
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
