package scheduler

import (
	"testing"
	"time"
)

// surplusInput is deliberately concentrated: every request is a morning
// apartment in R1, while R2 has idle capacity and no request.
func surplusInput() PlanInput {
	units1 := make([]UnitInput, 0, 10)
	units2 := make([]UnitInput, 0, 10)
	requests := make([]RequestInput, 0, 10)
	for i := 1; i <= 10; i++ {
		units1 = append(units1, UnitInput{
			ID: int64(i), Code: "R1-" + string(rune('A'+i)), Building: "A", Floor: 0, Type: UnitApart, Due: true,
		})
		requests = append(requests, RequestInput{
			RequestID: int64(i), UnitID: int64(i), Block: BlockMorning,
		})
	}
	for i := 11; i <= 20; i++ {
		units2 = append(units2, UnitInput{
			ID: int64(i), Code: "R2-" + string(rune('A'+i)), Building: "B", Floor: 0, Type: UnitRoom, Due: true,
		})
	}
	return PlanInput{
		Date: time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC),
		Residences: []ResidenceInput{
			{ID: 1, Units: units1},
			{ID: 2, Units: units2},
		},
		Requests: requests,
		NMax:     6,
	}
}

func TestReallocateSurplusMovesHalfDayFromIdleResidence(t *testing.T) {
	c := newPlanContext(surplusInput())

	morning := map[int64]int{1: 1, 2: 2}
	afternoon := map[int64]int{1: 1, 2: 2}

	before := c.evaluateResidence(1, morning[1], afternoon[1]).accepted
	moves, capReached := c.reallocateSurplus(morning, afternoon, 10)
	after := c.evaluateResidence(1, morning[1], afternoon[1]).accepted

	if moves == 0 {
		t.Fatal("reallocateSurplus made no move, want at least one")
	}
	if capReached {
		t.Fatal("reallocateSurplus hit the cap on a tiny scenario")
	}
	if after <= before {
		t.Fatalf("accepted R1 = %d -> %d, want an increase", before, after)
	}
	if morning[1] <= 1 || morning[2] >= 2 {
		t.Fatalf("morning allocation = %v, want a morning half-day moved from R2 to R1", morning)
	}
	if morning[1]+morning[2] != 3 {
		t.Fatalf("morning total = %d, want 3 preserved", morning[1]+morning[2])
	}
}

func TestBuildPlanSkipsSurplusPhaseWhenNothingIsRejected(t *testing.T) {
	input := PlanInput{
		Date: time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC),
		Residences: []ResidenceInput{{
			ID: 1,
			Units: []UnitInput{{
				ID: 1, Code: "1A0-CORR", Building: "A", Floor: 0, Type: UnitCorridor,
			}},
		}},
		NMax: 1,
	}

	plan := BuildPlan(input)
	if plan.NoCapacityBefore != 0 {
		t.Fatalf("NoCapacityBefore = %d, want 0", plan.NoCapacityBefore)
	}
	if plan.Phase2Moves != 0 {
		t.Fatalf("Phase2Moves = %d, want 0", plan.Phase2Moves)
	}
}
