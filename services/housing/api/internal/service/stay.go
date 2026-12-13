// Package service provides functionality for service.
package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/repository"
)

type Stays struct {
	stays     *repository.StayRepository
	inventory *repository.InventoryRepository
	directory StudentDirectory
	loc       *time.Location
	now       func() time.Time
}

func NewStays(
	stays *repository.StayRepository,
	inventory *repository.InventoryRepository,
	directory StudentDirectory,
	loc *time.Location,
) *Stays {
	if loc == nil {
		loc = time.UTC
	}
	return &Stays{
		stays:     stays,
		inventory: inventory,
		directory: directory,
		loc:       loc,
		now:       time.Now,
	}
}

func (s *Stays) List(ctx context.Context, acct model.Account, f model.StayFilter) ([]model.Stay, error) {
	if !acct.CanReadStays() {
		return nil, model.Forbidden("housing staff role required")
	}
	if f.Status != nil && !model.IsValidStayStatus(*f.Status) {
		return nil, model.Invalid("status", "unknown_status", "unknown stay status")
	}
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}
	campus := acct.CampusID
	f.CampusID = &campus
	return s.stays.List(ctx, f)
}

func (s *Stays) Get(ctx context.Context, acct model.Account, id int64) (*model.Stay, error) {
	if !acct.IsStudent() && !acct.CanReadStays() {
		return nil, model.Forbidden("role not allowed")
	}
	if acct.CanReadStays() {
		// Fail before the database query when the role is campus-scoped but
		// the token carries no campus.
		if err := acct.RequireCampus(); err != nil {
			return nil, err
		}
	}

	stay, campusID, err := s.stays.Get(ctx, id)
	if err != nil {
		if errors.Is(err, model.ErrStayNotFound) {
			return nil, model.NotFound("stay_not_found", "no stay with this id")
		}
		return nil, err
	}

	switch {
	case acct.IsStudent():
		if stay.StudentID != acct.UserID {
			return nil, model.Forbidden("students may only read their own stay")
		}
	case acct.CanReadStays():
		if campusID != acct.CampusID {
			return nil, model.NotFound("stay_not_found", "no stay with this id")
		}
	default:
		return nil, model.Forbidden("role not allowed")
	}
	return stay, nil
}

func (s *Stays) GetMyStay(ctx context.Context, acct model.Account) (*model.Stay, error) {
	if !acct.IsStudent() {
		return nil, model.Forbidden("only students have a stay")
	}
	stay, err := s.stays.GetActiveByStudent(ctx, acct.UserID)
	if err != nil {
		if errors.Is(err, model.ErrStayNotFound) {
			return nil, model.NotFound("stay_not_found", "no active stay")
		}
		return nil, err
	}
	return stay, nil
}

func (s *Stays) LookupUserByEmail(ctx context.Context, acct model.Account, email string) (*model.DirectoryUserProfile, error) {
	if !acct.CanLookupHousingUsers() {
		return nil, model.Forbidden("housing manager, housing operator, or housekeeper supervisor only")
	}
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}

	email = strings.TrimSpace(email)
	if email == "" {
		return nil, model.Invalid("email", "required", "email is required")
	}
	if s.directory == nil {
		return nil, model.Unavailable("identity_unavailable", "identity directory is not configured")
	}

	user, err := s.directory.LookupByEmail(ctx, email)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrStudentNotFound):
			return nil, model.NotFound("user_not_found", "no matching user found")
		case errors.Is(err, model.ErrDirectoryUnavailable), errors.Is(err, model.ErrDirectoryMisconfigured):
			return nil, model.Unavailable("identity_unavailable", "cannot look up the user right now")
		default:
			return nil, model.Unavailable("identity_unavailable", "cannot look up the user right now")
		}
	}

	if user.CampusID != acct.CampusID {
		return nil, model.NotFound("user_not_found", "no matching user found")
	}

	allowed := false
	switch {
	case acct.IsHousingManager() || acct.IsHousingOperator():
		allowed = user.Role == "student" || user.Role == "guest"
	case acct.IsHousekeeperSupervisor():
		allowed = user.Role == "worker" &&
			user.WorkerRole == "housekeeper_operator" &&
			user.Status == "active"
	default:
		return nil, model.Forbidden("housing manager, housing operator, or housekeeper supervisor only")
	}
	if !allowed {
		return nil, model.NotFound("user_not_found", "no matching user found")
	}

	return user, nil
}

func (s *Stays) Create(ctx context.Context, acct model.Account, in model.CreateStayParams) (*model.Stay, error) {
	if !acct.CanManageStays() {
		return nil, model.Forbidden("housing manager only")
	}
	if err := validateCreate(in); err != nil {
		return nil, err
	}
	// A zero campus disables the campus filters used below; refuse it for
	// mutations so a malformed token cannot cross campus boundaries.
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}

	unit, err := s.stays.FindUnitWithPolicy(ctx, in.DormUnitID)
	if err != nil {
		if errors.Is(err, model.ErrUnitNotFound) {
			return nil, model.Invalid("dormUnitId", "unknown_unit", "no dorm unit with this id")
		}
		return nil, err
	}
	if !unit.IsLivingUnit() {
		return nil, model.Invalid("dormUnitId", "common_area", "stays cannot target common areas")
	}
	if unit.CampusID != acct.CampusID {
		return nil, model.Forbidden("unit belongs to another campus")
	}
	if err := s.validateStudent(ctx, unit, in.StudentID); err != nil {
		return nil, err
	}

	in.AssignedBy = acct.UserID
	stay, err := s.stays.CreateStay(ctx, in)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrUnitNotFound):
			return nil, model.Invalid("dormUnitId", "unknown_unit", "no dorm unit with this id")
		case errors.Is(err, model.ErrUnitNotLiving):
			return nil, model.Invalid("dormUnitId", "common_area", "stays cannot target common areas")
		case errors.Is(err, model.ErrUnitFull):
			return nil, model.Invalid("dormUnitId", "unit_full", "unit has no free capacity")
		case errors.Is(err, model.ErrStudentStayOverlap):
			return nil, model.Conflict("student_stay_overlap",
				"student already has a stay overlapping these dates")
		}
		return nil, err
	}
	return stay, nil
}

func (s *Stays) CheckIn(ctx context.Context, acct model.Account, id int64) (*model.Stay, error) {
	if !acct.CanCheckInOut() {
		return nil, model.Forbidden("housing manager or housing operator only")
	}
	planned, err := s.authorizeStay(ctx, acct, id)
	if err != nil {
		return nil, err
	}
	if err := validateCheckInWindow(planned, s.today()); err != nil {
		return nil, err
	}

	// Re-validate at the planned -> active boundary: the student may have
	// been suspended, moved campus, or the unit policy may have changed
	// since the stay was created.
	unit, err := s.stays.FindUnitWithPolicy(ctx, planned.DormUnitID)
	if err != nil {
		if errors.Is(err, model.ErrUnitNotFound) {
			return nil, model.NotFound("unit_not_found", "the stay's unit no longer exists")
		}
		return nil, err
	}
	if err := s.validateStudent(ctx, unit, planned.StudentID); err != nil {
		return nil, err
	}

	stay, err := s.stays.CheckInStay(ctx, id, acct.UserID)
	switch {
	case err == nil:
		return stay, nil
	case errors.Is(err, model.ErrStayNotFound):
		return nil, model.NotFound("stay_not_found", "no stay with this id")
	case errors.Is(err, model.ErrIllegalTransition):
		return nil, model.Conflict("illegal_transition", "only a planned stay can be checked in")
	case errors.Is(err, model.ErrUnitFull):
		return nil, model.Conflict("unit_full", "capacity exceeded at check-in")
	case errors.Is(err, model.ErrDuplicateActiveStay):
		return nil, model.Conflict("duplicate_active_stay", "student already has an active stay")
	case errors.Is(err, model.ErrStudentStayOverlap):
		return nil, model.Conflict("student_stay_overlap",
			"student already has a stay overlapping these dates")
	default:
		return nil, err
	}
}

func (s *Stays) CheckOut(ctx context.Context, acct model.Account, id int64) (*model.Stay, error) {
	if !acct.CanCheckInOut() {
		return nil, model.Forbidden("housing manager or housing operator only")
	}
	active, err := s.authorizeStay(ctx, acct, id)
	if err != nil {
		return nil, err
	}
	if err := validateCheckOutWindow(active, s.today()); err != nil {
		return nil, err
	}

	stay, err := s.stays.CheckOutStay(ctx, id, acct.UserID)
	switch {
	case err == nil:
		return stay, nil
	case errors.Is(err, model.ErrStayNotFound):
		return nil, model.NotFound("stay_not_found", "no stay with this id")
	case errors.Is(err, model.ErrIllegalTransition):
		return nil, model.Conflict("illegal_transition", "only an active stay can be checked out")
	default:
		return nil, err
	}
}

func (s *Stays) Cancel(ctx context.Context, acct model.Account, id int64, reason *string) (*model.Stay, error) {
	if !acct.CanManageStays() {
		return nil, model.Forbidden("housing manager only")
	}
	if _, err := s.authorizeStay(ctx, acct, id); err != nil {
		return nil, err
	}

	stay, err := s.stays.CancelStay(ctx, id, acct.UserID, reason)
	switch {
	case err == nil:
		return stay, nil
	case errors.Is(err, model.ErrStayNotFound):
		return nil, model.NotFound("stay_not_found", "no stay with this id")
	case errors.Is(err, model.ErrIllegalTransition):
		return nil, model.Conflict("illegal_transition", "only a planned stay can be cancelled")
	default:
		return nil, err
	}
}

// today returns the current calendar date in the service timezone, encoded as
// a UTC midnight time.Time so it compares cleanly with PostgreSQL DATE values.
func (s *Stays) today() time.Time {
	now := s.now().In(s.loc)
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Stays use half-open [start_date, end_date) ranges. Check-in is allowed on the
// start date and rejected once the end date is reached. Check-out only requires
// that the stay has started; late check-out remains possible.
func validateCheckInWindow(stay *model.Stay, today time.Time) error {
	if today.Before(stay.StartDate) {
		return model.Conflict("stay_not_started", "stay has not started yet")
	}
	if !today.Before(stay.EndDate) {
		return model.Conflict("stay_ended", "stay has already ended")
	}
	return nil
}

func validateCheckOutWindow(stay *model.Stay, today time.Time) error {
	if today.Before(stay.StartDate) {
		return model.Conflict("stay_not_started", "stay has not started yet")
	}
	return nil
}

func (s *Stays) authorizeStay(ctx context.Context, acct model.Account, id int64) (*model.Stay, error) {
	// Every mutation requires a real campus; a zero campus would disable the
	// comparison below and allow cross-campus check-in/out/cancel.
	if err := acct.RequireCampus(); err != nil {
		return nil, err
	}
	stay, campusID, err := s.stays.Get(ctx, id)
	if err != nil {
		if errors.Is(err, model.ErrStayNotFound) {
			return nil, model.NotFound("stay_not_found", "no stay with this id")
		}
		return nil, err
	}
	if campusID != acct.CampusID {
		return nil, model.NotFound("stay_not_found", "no stay with this id")
	}
	return stay, nil
}

// validateStudent checks the target against Identity before a stay is
// created or checked in. It uses a single Lookup call and fails closed when
// the directory is not configured or unavailable.
func (s *Stays) validateStudent(ctx context.Context, unit model.UnitWithPolicy, studentID int64) error {
	if s.directory == nil {
		return model.Unavailable("identity_unavailable", "identity directory is not configured")
	}

	user, err := s.directory.Lookup(ctx, studentID)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrStudentNotFound):
			return model.Invalid("studentId", "unknown_student", "no student with this id")
		case errors.Is(err, model.ErrDirectoryUnavailable),
			errors.Is(err, model.ErrDirectoryMisconfigured):
			return model.Unavailable("identity_unavailable", "cannot validate the student right now")
		default:
			return model.Unavailable("identity_unavailable", "cannot validate the student right now")
		}
	}

	if user.ID <= 0 || user.Role != "student" {
		return model.Invalid("studentId", "invalid_student_role", "user must have role=student")
	}
	if user.Status != "active" {
		return model.Invalid("studentId", "inactive_student", "student account must be active")
	}
	if user.CampusID <= 0 || user.CampusID != unit.CampusID {
		return model.Invalid("studentId", "student_campus_mismatch",
			"student and unit must belong to the same campus")
	}
	if user.Gender == "" {
		return model.Invalid("studentId", "student_gender_missing", "student gender is not on file")
	}

	ok := (unit.GenderPolicy == "male_only" && user.Gender == "male") ||
		(unit.GenderPolicy == "female_only" && user.Gender == "female")
	if !ok {
		return model.Invalid("studentId", "gender_policy_mismatch",
			"student does not match the residence gender policy")
	}
	return nil
}

func validateCreate(in model.CreateStayParams) error {
	switch {
	case in.StudentID <= 0:
		return model.Invalid("studentId", "required", "studentId is required")
	case in.DormUnitID <= 0:
		return model.Invalid("dormUnitId", "required", "dormUnitId is required")
	case in.StartDate.IsZero():
		return model.Invalid("startDate", "required", "startDate is required")
	case in.EndDate.IsZero():
		return model.Invalid("endDate", "required", "endDate is required")
	case !in.EndDate.After(in.StartDate):
		return model.Invalid("endDate", "before_start_date", "endDate must be after startDate")
	}
	return nil
}
