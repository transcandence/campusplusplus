// Package model contains the housing domain types shared by the repository,
// service and handler layers. It intentionally does not import the generated
// handler types: the HTTP DTOs are mapped at the edge.
package model

import "time"

type CleaningSlot string

const (
	CleaningSlotMorning   CleaningSlot = "morning"
	CleaningSlotAfternoon CleaningSlot = "afternoon"
)

func (s CleaningSlot) Valid() bool {
	switch s {
	case CleaningSlotMorning, CleaningSlotAfternoon:
		return true
	}
	return false
}

type CleaningRequest struct {
	ID              int64
	DormUnitID      int64
	StudentID       int64
	StayID          int64
	ScheduledDate   time.Time
	Slot            CleaningSlot
	Status          string
	RejectionReason *string
	RejectedAt      *time.Time
	RejectedBy      *int64
	Year            int
	ISOWeek         int
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// CleaningRequestFilter is the supervisor/manager request list filter. The
// campus scope is enforced by the service, not supplied by the client.
type CleaningRequestFilter struct {
	Date        *time.Time
	Status      *string
	ResidenceID *int64
}

// CleaningShiftFilter is the supervisor/manager shift list filter.
type CleaningShiftFilter struct {
	Date        *time.Time
	ResidenceID *int64
}

type CleaningShift struct {
	ID int64
	// OperatorID is nil while a planned shift is unassigned.
	OperatorID   *int64
	SupervisorID int64
	CampusID     int64
	ResidenceID  int64
	ShiftDate    time.Time
	Block        string
	StartTime    string
	EndTime      string
	Status       string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type CleaningTask struct {
	ID                    int64
	ShiftID               int64
	DormUnitID            int64
	DormUnitCode          string
	DormUnitType          string
	ResidenceName         string
	BuildingCode          string
	FloorNumber           int
	CleaningRequestID     *int64
	Block                 string
	TaskOrder             int
	Status                string
	PlannedStartTime      *string
	PlannedEndTime        *string
	TravelSeconds         int
	StartedAt             *time.Time
	CompletedAt           *time.Time
	ActualDurationSeconds *int
	Notes                 *string
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

type HousekeeperAssignment struct {
	ID          int64
	UserID      int64
	ResidenceID int64
	CreatedAt   time.Time
}

type TaskFilter struct {
	ShiftID    *int64
	Status     *string
	DormUnitID *int64
}

const (
	CleaningRequestStatusPending   = "pending"
	CleaningRequestStatusScheduled = "scheduled"
	CleaningRequestStatusCompleted = "completed"
	CleaningRequestStatusCancelled = "cancelled"
	CleaningRequestStatusRejected  = "rejected"

	CleaningShiftStatusPlanned    = "planned"
	CleaningShiftStatusInProgress = "in_progress"
	CleaningShiftStatusCompleted  = "completed"
	CleaningShiftStatusCancelled  = "cancelled"

	CleaningTaskStatusPending    = "pending"
	CleaningTaskStatusInProgress = "in_progress"
	CleaningTaskStatusDone       = "done"
	CleaningTaskStatusSkipped    = "skipped"
)

// Rejection reasons are set by the scheduler when it cannot accept a request.
// They are stored in cleaning_requests.rejection_reason.
const (
	RejectionReasonNoCapacity = "no_capacity"
	RejectionReasonNoShift    = "no_shift"
	RejectionReasonExpired    = "expired"
	RejectionReasonStayEnded  = "stay_ended"
)

func IsValidRejectionReason(reason string) bool {
	switch reason {
	case RejectionReasonNoCapacity,
		RejectionReasonNoShift,
		RejectionReasonExpired,
		RejectionReasonStayEnded:
		return true
	}
	return false
}
