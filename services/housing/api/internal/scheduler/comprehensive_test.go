package scheduler

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"testing"
	"time"
)

// comprehensiveReasons is the complete set of rejection reasons the scheduler
// may attach to a request.
var comprehensiveReasons = map[string]bool{
	RejectNoCapacity: true,
	RejectNoShift:    true,
	RejectStayEnded:  true,
	RejectExpired:    true,
}

// checkPlanInvariants validates every structural guarantee of a plan. It is
// intentionally stricter than the per-feature tests: every accepted request
// appears once, every rejected request appears nowhere, common areas are all
// placed when the plan is feasible, and every task belongs to its request.
func checkPlanInvariants(t *testing.T, input PlanInput, plan Plan) {
	t.Helper()

	requestByID := make(map[int64]RequestInput, len(input.Requests))
	for _, req := range input.Requests {
		requestByID[req.RequestID] = req
	}

	if got, want := len(plan.Accepted)+len(plan.Rejected), len(input.Requests); got != want {
		t.Fatalf("accepted+rejected = %d, want %d", got, want)
	}

	accepted := make(map[int64]struct{}, len(plan.Accepted))
	rejected := make(map[int64]struct{}, len(plan.Rejected))
	for _, id := range plan.Accepted {
		if _, ok := requestByID[id]; !ok {
			t.Fatalf("accepted request %d is not in the input", id)
		}
		if _, dup := accepted[id]; dup {
			t.Fatalf("request %d accepted twice", id)
		}
		accepted[id] = struct{}{}
	}
	for _, id := range plan.Rejected {
		if _, ok := requestByID[id]; !ok {
			t.Fatalf("rejected request %d is not in the input", id)
		}
		if _, dup := rejected[id]; dup {
			t.Fatalf("request %d rejected twice", id)
		}
		if _, both := accepted[id]; both {
			t.Fatalf("request %d is both accepted and rejected", id)
		}
		rejected[id] = struct{}{}
	}

	seen := make(map[int64]int)
	commonPlaced := 0
	commonTotal := countCommonUnits(input)

	for _, shift := range plan.Shifts {
		if len(shift.Tasks) == 0 {
			t.Fatalf("empty shift %d/%s", shift.Residence, shift.Block)
		}
		if shift.Effective() > ShiftCapacity {
			t.Fatalf("shift %d/%s effective=%d > %d", shift.Residence, shift.Block, shift.Effective(), ShiftCapacity)
		}

		for _, task := range shift.Tasks {
			if task.Duration != DurationFor(task.UnitType) {
				t.Fatalf("task %s duration=%d, want %d", task.UnitCode, task.Duration, DurationFor(task.UnitType))
			}
			if task.RequestID == nil {
				commonPlaced++
				continue
			}

			req, ok := requestByID[*task.RequestID]
			if !ok {
				t.Fatalf("task %s references unknown request %d", task.UnitCode, *task.RequestID)
			}
			if req.UnitID != task.UnitID {
				t.Fatalf("request %d unit=%d, task unit=%d", req.RequestID, req.UnitID, task.UnitID)
			}
			if req.Block != shift.Block {
				t.Fatalf("request %d block=%s, shift block=%s", req.RequestID, req.Block, shift.Block)
			}
			seen[req.RequestID]++
		}
	}

	for id, count := range seen {
		if count != 1 {
			t.Fatalf("request %d placed %d times", id, count)
		}
	}
	for id := range accepted {
		if seen[id] != 1 {
			t.Fatalf("accepted request %d is not placed exactly once", id)
		}
	}
	for id := range rejected {
		if seen[id] != 0 {
			t.Fatalf("rejected request %d is still placed", id)
		}
	}

	if input.NMax > 0 && len(plan.OverBudget) == 0 && commonPlaced != commonTotal {
		t.Fatalf("common placed = %d, want %d", commonPlaced, commonTotal)
	}
	if input.NMax > 0 && len(plan.OverBudget) == 0 && len(plan.Shifts) > 2*input.NMax {
		t.Fatalf("shifts = %d > 2*NMax = %d", len(plan.Shifts), 2*input.NMax)
	}

	// One operator works at most one morning and one afternoon shift, so each
	// block is capped by the operator budget. This is what makes the plan
	// writable: a plan that needs more morning (or afternoon) half-days than
	// operators cannot be staffed even when the total fits in 2*NMax.
	if input.NMax > 0 && len(plan.OverBudget) == 0 {
		morning, afternoon := 0, 0
		for _, shift := range plan.Shifts {
			if shift.Block == BlockMorning {
				morning++
			} else {
				afternoon++
			}
		}
		if morning > input.NMax || afternoon > input.NMax {
			t.Fatalf("block needs more operators than NMax=%d: morning=%d afternoon=%d",
				input.NMax, morning, afternoon)
		}
		pairs, singles := PairShifts(plan.Shifts)
		if needed := len(pairs) + len(singles); needed > input.NMax {
			t.Fatalf("pairing needs %d operators, NMax=%d", needed, input.NMax)
		}
	}

	for _, id := range plan.NoCapacity {
		if _, ok := rejected[id]; !ok {
			t.Fatalf("no_capacity request %d is not rejected", id)
		}
		if got := plan.RejectReasons[id]; got != RejectNoCapacity {
			t.Fatalf("request %d reason=%q, want %q", id, got, RejectNoCapacity)
		}
	}
	for id := range rejected {
		reason := plan.RejectReasons[id]
		if reason == "" {
			t.Fatalf("rejected request %d has no reason", id)
		}
		if !comprehensiveReasons[reason] {
			t.Fatalf("request %d has unknown reason %q", id, reason)
		}
	}
}

func TestComprehensiveScenarios(t *testing.T) {
	allMorning := dbSeedInput(true)
	for i := range allMorning.Requests {
		allMorning.Requests[i].Block = BlockMorning
	}
	allAfternoon := dbSeedInput(true)
	for i := range allAfternoon.Requests {
		allAfternoon.Requests[i].Block = BlockAfternoon
	}

	cases := []struct {
		name  string
		input PlanInput
	}{
		{name: "small mixed scene", input: scene()},
		{name: "real layout common only", input: dbSeedInput(false)},
		{name: "real layout all requests", input: dbSeedInput(true)},
		{name: "real layout all morning", input: allMorning},
		{name: "real layout all afternoon", input: allAfternoon},
		{name: "real layout one operator", input: PlanInput{
			Residences: dbSeedInput(false).Residences,
			NMax:       1,
		}},
		{name: "no operator budget", input: PlanInput{
			Residences: dbSeedInput(false).Residences,
			NMax:       0,
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first := BuildPlan(tc.input)
			checkPlanInvariants(t, tc.input, first)

			second := BuildPlan(tc.input)
			if a, b := canonical(first), canonical(second); a != b {
				t.Fatalf("non-deterministic plan")
			}
		})
	}
}

// randomWeekInput builds one day of a random week. Every due living unit has a
// high chance of asking for a cleaning, and the morning/afternoon split varies
// per residence like real demand.
func randomWeekInput(
	base PlanInput,
	due map[int64]bool,
	rng *rand.Rand,
	date time.Time,
	nextRequestID *int64,
) (PlanInput, map[int64]int64) {
	residences := make([]ResidenceInput, 0, len(base.Residences))
	requests := make([]RequestInput, 0)
	requestUnit := make(map[int64]int64)

	for _, res := range base.Residences {
		morningPercent := 20 + rng.Intn(61) // 20..80
		units := make([]UnitInput, 0, len(res.Units))
		for _, unit := range res.Units {
			unit.Due = due[unit.ID]
			units = append(units, unit)
			if unit.Type.IsCommon() || !due[unit.ID] {
				continue
			}
			// 90 % of due units request each day. Rejected units stay due and
			// can ask again on a later day.
			if rng.Intn(100) >= 90 {
				continue
			}
			block := BlockMorning
			if rng.Intn(100) >= morningPercent {
				block = BlockAfternoon
			}
			id := *nextRequestID
			*nextRequestID = *nextRequestID + 1
			requests = append(requests, RequestInput{
				RequestID: id, UnitID: unit.ID, Block: block,
			})
			requestUnit[id] = unit.ID
		}
		residences = append(residences, ResidenceInput{ID: res.ID, Units: units})
	}

	return PlanInput{
		Date:       date,
		Residences: residences,
		Requests:   requests,
		NMax:       113,
	}, requestUnit
}

func TestComprehensiveRandomizedWeeks(t *testing.T) {
	weekSeeds := 10
	if raw := os.Getenv("SCHEDULER_WEEK_SEEDS"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			weekSeeds = n
		}
	}
	const days = 6
	start := time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC) // Monday

	for seed := 1; seed <= weekSeeds; seed++ {
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			base := dbSeedInput(false)
			due := make(map[int64]bool)
			livingTotal := 0
			for _, res := range base.Residences {
				for _, unit := range res.Units {
					if unit.Type.IsCommon() {
						continue
					}
					due[unit.ID] = true
					livingTotal++
				}
			}
			commonTotal := countCommonUnits(base)
			rng := rand.New(rand.NewSource(int64(seed)))
			nextRequestID := int64(1)
			accepted := 0
			validShifts := 0
			totalShifts := 0

			for day := 0; day < days; day++ {
				input, requestUnit := randomWeekInput(base, due, rng, start.AddDate(0, 0, day), &nextRequestID)
				plan := BuildPlan(input)
				checkPlanInvariants(t, input, plan)

				commonPlaced := 0
				for _, shift := range plan.Shifts {
					totalShifts++
					if shift.Effective() >= MinShiftFill {
						validShifts++
					}
					for _, task := range shift.Tasks {
						if task.IsCommon() {
							commonPlaced++
						}
					}
				}
				if commonPlaced != commonTotal {
					t.Fatalf("day %d: common placed=%d, want %d", day+1, commonPlaced, commonTotal)
				}
				for _, id := range plan.Accepted {
					accepted++
					due[requestUnit[id]] = false
				}
			}

			coverage := float64(accepted) / float64(livingTotal)
			validRatio := float64(validShifts) / float64(totalShifts)
			t.Logf("seed=%d coverage=%.1f%% valid=%.1f%% accepted=%d/%d shifts=%d",
				seed, coverage*100, validRatio*100, accepted, livingTotal, totalShifts)

			if coverage < 0.80 {
				t.Fatalf("weekly coverage=%.1f%%, want >= 80%%", coverage*100)
			}
			if validRatio < 0.95 {
				t.Fatalf("valid shifts=%.1f%%, want >= 95%%", validRatio*100)
			}
		})
	}
}

func TestComprehensiveInfeasibleBudget(t *testing.T) {
	var units []UnitInput
	next := int64(0)
	add := func(code string, typ UnitType) {
		next++
		units = append(units, UnitInput{
			ID: next, Code: code, Building: "A", Floor: 0, Type: typ,
		})
	}
	for i := 0; i < 20; i++ {
		add(fmt.Sprintf("K%d", i), UnitKitchen)
	}
	add("L0", UnitLaundry)
	add("L1", UnitLaundry)

	input := PlanInput{
		Residences: []ResidenceInput{{ID: 1, Units: units}},
		NMax:       1,
	}
	plan := BuildPlan(input)
	if len(plan.OverBudget) == 0 {
		t.Fatal("expected an infeasible plan")
	}
	checkPlanInvariants(t, input, plan)
}

// TestComprehensiveForeignCampusRequests checks that a request targeting a unit
// outside the plan's residences is left untouched. A scheduler run for one
// campus must never accept or reject another campus' pending requests.
func TestComprehensiveForeignCampusRequests(t *testing.T) {
	input := scene()
	foreignID := int64(9_999_999)
	foreignUnit := int64(8_888_888)
	input.Requests = append(input.Requests, RequestInput{
		RequestID: foreignID,
		UnitID:    foreignUnit,
		Block:     BlockMorning,
	})

	plan := BuildPlan(input)

	for _, id := range plan.Accepted {
		if id == foreignID {
			t.Fatalf("foreign-campus request %d was accepted", id)
		}
	}
	for _, id := range plan.Rejected {
		if id == foreignID {
			t.Fatalf("foreign-campus request %d was rejected", id)
		}
	}
	if reason, ok := plan.RejectReasons[foreignID]; ok {
		t.Fatalf("foreign-campus request %d got reason %q", foreignID, reason)
	}
}

func BenchmarkBuildPlanRealSeed(b *testing.B) {
	input := dbSeedInput(true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		BuildPlan(input)
	}
}
