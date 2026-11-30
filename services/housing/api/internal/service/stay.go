package service

import (
	"context"
	"errors"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/repository"
)

type Stays struct {
	stays     *repository.StayRepository
	inventory *repository.InventoryRepository
	directory StudentDirectory
}

func NewStays(
	stays *repository.StayRepository,
	inventory *repository.InventoryRepository,
	directory StudentDirectory,
) *Stays {
	return &Stays{stays: stays, inventory: inventory, directory: directory}
}

func (s *Stays) List(ctx context.Context, acct model.Account, f model.StayFilter) ([]model.Stay, error) {
	if !acct.CanReadStays() {
		return nil, model.Forbidden("housing manager or supervisor only")
	}
	if f.Status != nil && !model.IsValidStayStatus(*f.Status) {
		return nil, model.Invalid("status", "unknown_status", "unknown stay status")
	}
	if acct.CampusID != 0 {
		campus := acct.CampusID
		f.CampusID = &campus
	}
	return s.stays.List(ctx, f)
}

func (s *Stays) Get(ctx context.Context, acct model.Account, id int64) (*model.Stay, error) {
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
		if acct.CampusID != 0 && campusID != acct.CampusID {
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

func (s *Stays) Create(ctx context.Context, acct model.Account, in model.CreateStayParams) (*model.Stay, error) {
	if !acct.CanManageStays() {
		return nil, model.Forbidden("housing manager only")
	}
	if err := validateCreate(in); err != nil {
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
	if acct.CampusID != 0 && unit.CampusID != acct.CampusID {
		return nil, model.Forbidden("unit belongs to another campus")
	}
	if err := s.checkGenderPolicy(ctx, unit, in.StudentID); err != nil {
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
		}
		return nil, err
	}
	return stay, nil
}

func (s *Stays) CheckIn(ctx context.Context, acct model.Account, id int64) (*model.Stay, error) {
	if !acct.CanManageStays() {
		return nil, model.Forbidden("housing manager only")
	}
	if err := s.authorizeStay(ctx, acct, id); err != nil {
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
	default:
		return nil, err
	}
}

func (s *Stays) CheckOut(ctx context.Context, acct model.Account, id int64) (*model.Stay, error) {
	if !acct.CanManageStays() {
		return nil, model.Forbidden("housing manager only")
	}
	if err := s.authorizeStay(ctx, acct, id); err != nil {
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
	if err := s.authorizeStay(ctx, acct, id); err != nil {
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

// authorizeStay is the campus visibility check shared by the three transitions.
func (s *Stays) authorizeStay(ctx context.Context, acct model.Account, id int64) error {
	_, campusID, err := s.stays.Get(ctx, id)
	if err != nil {
		if errors.Is(err, model.ErrStayNotFound) {
			return model.NotFound("stay_not_found", "no stay with this id")
		}
		return err
	}
	if acct.CampusID != 0 && campusID != acct.CampusID {
		return model.NotFound("stay_not_found", "no stay with this id")
	}
	return nil
}

func (s *Stays) checkGenderPolicy(ctx context.Context, unit model.UnitWithPolicy, studentID int64) error {
	if s.directory == nil {
		return nil // directory not wired (local runs without identity)
	}

	gender, err := s.directory.Gender(ctx, studentID)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrStudentNotFound):
			return model.Invalid("studentId", "unknown_student", "no student with this id")
		case errors.Is(err, model.ErrDirectoryMisconfigured):
			// 500: our misconfiguration, not the caller's fault. The handler
			// hides the detail; the client logs it at the boundary.
			return err
		default:
			return model.Unavailable("identity_unavailable", "cannot resolve the student's gender")
		}
	}

	// Identity may hold a NULL gender; that cannot satisfy either policy.
	if gender == "" {
		return model.Invalid("studentId", "gender_policy_mismatch", "student gender is not on file")
	}

	ok := (unit.GenderPolicy == "male_only" && gender == "male") ||
		(unit.GenderPolicy == "female_only" && gender == "female")
	if !ok {
		return model.Invalid("studentId", "gender_policy_mismatch", "student does not match the residence gender policy")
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
	case in.EndDate.Before(in.StartDate):
		return model.Invalid("endDate", "before_start_date", "endDate must not be before startDate")
	}
	return nil
}
