// Package model provides functionality for model.
package model

import (
	"errors"
	"net/http"
)

var (
	ErrStudentNotFound                  = errors.New("student not found")
	ErrDirectoryUnavailable             = errors.New("identity directory unavailable")
	ErrDirectoryMisconfigured           = errors.New("identity client misconfigured")
	ErrNoActiveStay                     = errors.New("no active stay")
	ErrNotTomorrow                      = errors.New("scheduled date must be tomorrow")
	ErrOutsideBookingWindow             = errors.New("cleaning requests are only accepted between 20:00 and 23:59")
	ErrInvalidSlot                      = errors.New("invalid cleaning slot")
	ErrUnitCleanedRecently              = errors.New("dorm unit was cleaned less than 7 days ago")
	ErrSundayNoLiving                   = errors.New("no living-unit cleaning on Sunday")
	ErrWeeklyQuotaExceeded              = errors.New("weekly cleaning quota exceeded")
	ErrTaskNotFound                     = errors.New("cleaning task not found")
	ErrInvalidTaskTransition            = errors.New("invalid cleaning task transition")
	ErrCleaningRequestNotFound          = errors.New("cleaning request not found")
	ErrInvalidCleaningRequestTransition = errors.New("invalid cleaning request transition")
	ErrAssignmentExists                 = errors.New("housekeeper assignment already exists")
	ErrAssignmentNotFound               = errors.New("housekeeper assignment not found")
	ErrResidenceNotFound                = errors.New("residence not found")
	ErrInvalidInput                     = errors.New("invalid input")

	// Assignment target validation. The target user lives in the Identity
	// service, so these are deliberately distinct from ErrStudentNotFound:
	// the handler can return a precise field error without leaking the
	// internal directory error.
	ErrAssignmentUserNotFound       = errors.New("housekeeper assignment target not found")
	ErrAssignmentUserNotOperator    = errors.New("housekeeper assignment target is not a housekeeper operator")
	ErrAssignmentUserInactive       = errors.New("housekeeper assignment target is not active")
	ErrAssignmentCampusMismatch     = errors.New("housekeeper assignment target and residence are on different campuses")
	ErrAssignmentResidenceForbidden = errors.New("residence is outside the manager's campus")

	// Shift operator assignment. A shift can be unassigned (operator_id NULL)
	// and reassigned by a housekeeper supervisor while it is still planned.
	ErrShiftNotFound                = errors.New("cleaning shift not found")
	ErrInvalidShiftTransition       = errors.New("cleaning shift is not planned")
	ErrShiftOperatorNotFound        = errors.New("shift operator not found")
	ErrShiftOperatorNotOperator     = errors.New("shift operator is not a housekeeper operator")
	ErrShiftOperatorInactive        = errors.New("shift operator is not active")
	ErrShiftOperatorCampusMismatch  = errors.New("shift operator is on another campus")
	ErrShiftOperatorAlreadyAssigned = errors.New("operator already has a shift for this date and block")
)

var (
	ErrStayNotFound        = errors.New("stay not found")
	ErrUnitNotFound        = errors.New("dorm unit not found")
	ErrUnitNotLiving       = errors.New("dorm unit is not a living unit")
	ErrUnitFull            = errors.New("dorm unit has no free capacity")
	ErrIllegalTransition   = errors.New("illegal stay state transition")
	ErrDuplicateActiveStay = errors.New("student already has an active stay")
	ErrStudentStayOverlap  = errors.New("student already has a stay overlapping these dates")
)

type AppError struct {
	Status int
	Code   string
	Detail string
	Field  string
}

func (e *AppError) Error() string { return e.Code + ": " + e.Detail }

func NotFound(code, detail string) *AppError {
	return &AppError{http.StatusNotFound, code, detail, ""}
}

func Forbidden(detail string) *AppError {
	return &AppError{http.StatusForbidden, "forbidden", detail, ""}
}

func Conflict(code, detail string) *AppError {
	return &AppError{http.StatusConflict, code, detail, ""}
}

func Invalid(field, code, detail string) *AppError {
	return &AppError{http.StatusUnprocessableEntity, code, detail, field}
}

func Unavailable(code, detail string) *AppError {
	return &AppError{http.StatusServiceUnavailable, code, detail, ""}
}
