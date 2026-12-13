// Package scheduler implements the cleaning scheduling algorithm (algo2).
//
// It is pure: it takes plain inputs (units, requests, operator budget) and
// returns a plan (shifts of tasks). It does not talk to the database, the
// HTTP layer or any external service, so it can be tested in isolation.
package scheduler

import "time"

// ShiftCapacity is the number of working minutes in one half-day block.
const ShiftCapacity = 240

// MinShiftFill is the minimum effective fill (work + travel) of a valid block.
const MinShiftFill = 210

// UnitType mirrors the housing dorm_unit_type enum.
type UnitType string

const (
	UnitRoom     UnitType = "room"
	UnitApart    UnitType = "apart"
	UnitCorridor UnitType = "corridor"
	UnitKitchen  UnitType = "kitchen"
	UnitLaundry  UnitType = "laundry"
)

// DurationFor returns the average cleaning time, in minutes, for a unit type.
// These are the "average task times" of the algorithm document.
func DurationFor(t UnitType) int {
	switch t {
	case UnitRoom:
		return 30
	case UnitApart:
		return 60
	case UnitCorridor:
		return 15
	case UnitKitchen:
		return 45
	case UnitLaundry:
		return 50
	default:
		return 0
	}
}

// IsCommon reports whether the unit type is a common area (cleaned every day).
func (t UnitType) IsCommon() bool {
	switch t {
	case UnitCorridor, UnitKitchen, UnitLaundry:
		return true
	default:
		return false
	}
}

// Rejection reasons produced by the scheduler. They mirror the values stored
// in cleaning_requests.rejection_reason.
const (
	RejectNoCapacity = "no_capacity"
	RejectNoShift    = "no_shift"
	RejectStayEnded  = "stay_ended"
	RejectExpired    = "expired"
)

// Block is a half-day worked by an operator.
type Block string

const (
	BlockMorning   Block = "morning"
	BlockAfternoon Block = "afternoon"
)

// Valid reports whether the block is a known half-day.
func (b Block) Valid() bool {
	return b == BlockMorning || b == BlockAfternoon
}

// Task is a cleaning task to place in a shift.
type Task struct {
	ID        int64
	Block     Block
	Residence int64
	UnitID    int64
	UnitCode  string
	Building  string
	Floor     int
	UnitType  UnitType
	Duration  int
	RequestID *int64 // nil for common areas
}

// IsCommon reports whether the task is an obligatory common area.
func (t *Task) IsCommon() bool { return t.RequestID == nil }

// Shift is one operator half-day (one block) holding an ordered task list.
type Shift struct {
	Block        Block
	Residence    int64
	OperatorSlot int
	Tasks        []*Task
}

// Fill is the sum of the task durations, in minutes.
func (s *Shift) Fill() int {
	total := 0
	for _, t := range s.Tasks {
		total += t.Duration
	}
	return total
}

// Travel is the walking time between consecutive tasks, in minutes.
func (s *Shift) Travel() int { return travelOf(s.Tasks) }

// Effective is the occupied time of the shift: work + travel.
func (s *Shift) Effective() int { return s.Fill() + s.Travel() }

// Empty reports whether the shift holds no task.
func (s *Shift) Empty() bool { return len(s.Tasks) == 0 }

// Plan is the output of one scheduling run.
type Plan struct {
	Shifts   []*Shift
	Accepted []int64 // request IDs placed in a shift
	Rejected []int64 // request IDs that could not be placed
	// NoCapacity is the subset of Rejected that could not be placed because
	// the residence operator budget was full.
	NoCapacity []int64
	// RejectReasons maps a rejected request id to its reason. Missing entries
	// default to no_shift when the plan is written.
	RejectReasons map[int64]string
	// OverBudget lists residences whose packing needed more half-days than
	// their operator-day budget. A plan with an entry here is not writable:
	// it would need more operators than the campus has.
	OverBudget []int64
	// NoCapacityBefore is the number of no_capacity rejections before the
	// targeted surplus-reallocation phase. Zero when the phase was not needed.
	NoCapacityBefore int
	// Phase2Moves is the number of half-days moved from a residence with no
	// rejected request to a residence that still had rejected requests.
	Phase2Moves int
	// Phase2CapReached reports whether the targeted phase stopped at its
	// safety cap instead of reaching a local optimum.
	Phase2CapReached bool
}

// UnitInput is one spatial unit exposed to the scheduler.
type UnitInput struct {
	ID       int64
	Code     string
	Building string
	Floor    int
	Type     UnitType
	// Due marks a living unit that has not been cleaned for at least 7 days.
	// It drives the alpha allocation; it is ignored for common areas.
	Due bool
}

// ResidenceInput groups the units of one residence.
type ResidenceInput struct {
	ID    int64
	Units []UnitInput
}

// RequestInput is one living request considered for planning. RejectReason is
// set by the caller when the request is invalid before packing (for example a
// stay that ended or a request whose date has passed).
type RequestInput struct {
	RequestID    int64
	UnitID       int64
	Block        Block
	RejectReason string
}

// PlanInput is everything needed to build one day's plan.
type PlanInput struct {
	Date       time.Time
	Residences []ResidenceInput
	Requests   []RequestInput
	NMax       int
	// AllowSunday lifts the common-only Sunday rule. It is used by demo mode
	// only; production keeps the default (false).
	AllowSunday bool
}
