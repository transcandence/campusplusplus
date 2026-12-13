package scheduler

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// buildResidence creates a synthetic residence: `floors` floors, each with a
// corridor and `unitsPerFloor` living units, plus one kitchen and one laundry
// on the ground floor.
func buildResidence(resID int64, building string, floors, unitsPerFloor int, typ UnitType) []UnitInput {
	units := make([]UnitInput, 0)
	next := resID * 100000
	add := func(code string, floor int, t UnitType, due bool) {
		next++
		units = append(units, UnitInput{
			ID:       next,
			Code:     code,
			Building: building,
			Floor:    floor,
			Type:     t,
			Due:      due,
		})
	}
	for f := 0; f < floors; f++ {
		add(fmt.Sprintf("R%d%s%d-CORR", resID, building, f), f, UnitCorridor, false)
		for u := 0; u < unitsPerFloor; u++ {
			add(fmt.Sprintf("R%d%s%d-%d", resID, building, f, u+1), f, typ, true)
		}
	}
	add(fmt.Sprintf("R%d%s0-KITCH", resID, building), 0, UnitKitchen, false)
	add(fmt.Sprintf("R%d%s0-LAUND", resID, building), 0, UnitLaundry, false)
	return units
}

// scene builds a small deterministic input: three residences and a request for
// every living unit, alternating morning/afternoon.
func scene() PlanInput {
	res1 := buildResidence(1, "A", 2, 2, UnitApart)
	res2 := buildResidence(2, "A", 2, 3, UnitRoom)
	res3 := buildResidence(3, "A", 2, 2, UnitRoom)

	requests := make([]RequestInput, 0)
	reqID := int64(1)
	for _, units := range [][]UnitInput{res1, res2, res3} {
		i := 0
		for _, u := range units {
			if u.Type.IsCommon() {
				continue
			}
			block := BlockMorning
			if i%2 == 1 {
				block = BlockAfternoon
			}
			i++
			requests = append(requests, RequestInput{RequestID: reqID, UnitID: u.ID, Block: block})
			reqID++
		}
	}

	return PlanInput{
		Residences: []ResidenceInput{
			{ID: 1, Units: res1},
			{ID: 2, Units: res2},
			{ID: 3, Units: res3},
		},
		Requests: requests,
		NMax:     12,
	}
}

func countCommonUnits(input PlanInput) int {
	total := 0
	for _, res := range input.Residences {
		for _, u := range res.Units {
			if u.Type.IsCommon() {
				total++
			}
		}
	}
	return total
}

// TestCommonNeverRejected checks that every common area ends up in a shift.
func TestCommonNeverRejected(t *testing.T) {
	input := scene()
	plan := BuildPlan(input)

	placed := 0
	for _, s := range plan.Shifts {
		for _, task := range s.Tasks {
			if task.IsCommon() {
				placed++
			}
		}
	}
	if want := countCommonUnits(input); placed != want {
		t.Fatalf("common placed = %d, want %d", placed, want)
	}
}

// TestCapacity checks that no shift exceeds 240 minutes of work + travel.
func TestCapacity(t *testing.T) {
	plan := BuildPlan(scene())
	for _, s := range plan.Shifts {
		if s.Effective() > ShiftCapacity {
			t.Fatalf("shift %d/%s effective=%d > %d", s.Residence, s.Block, s.Effective(), ShiftCapacity)
		}
	}
}

// TestRequestsPartitioned checks that accepted+rejected partition the requests
// and that accepted requests appear exactly once in the plan.
func TestRequestsPartitioned(t *testing.T) {
	input := scene()
	plan := BuildPlan(input)

	if len(plan.Accepted)+len(plan.Rejected) != len(input.Requests) {
		t.Fatalf("accepted(%d)+rejected(%d) != requests(%d)",
			len(plan.Accepted), len(plan.Rejected), len(input.Requests))
	}

	seen := make(map[int64]int)
	for _, s := range plan.Shifts {
		for _, task := range s.Tasks {
			if task.RequestID != nil {
				seen[*task.RequestID]++
			}
		}
	}
	for id, count := range seen {
		if count != 1 {
			t.Fatalf("request %d placed %d times", id, count)
		}
	}
	for _, id := range plan.Accepted {
		if seen[id] != 1 {
			t.Fatalf("accepted request %d not in plan", id)
		}
	}
}

// TestDeterministic checks that the same input yields the same plan.
func TestDeterministic(t *testing.T) {
	first := canonical(BuildPlan(scene()))
	second := canonical(BuildPlan(scene()))
	if first != second {
		t.Fatalf("non-deterministic plan:\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
}

// TestCommonWithoutRequests checks that common areas are still cleaned when no
// student requests anything.
func TestCommonWithoutRequests(t *testing.T) {
	input := scene()
	input.Requests = nil
	plan := BuildPlan(input)

	placed := 0
	for _, s := range plan.Shifts {
		for _, task := range s.Tasks {
			if task.IsCommon() {
				placed++
			}
		}
	}
	if want := countCommonUnits(input); placed != want {
		t.Fatalf("common placed = %d, want %d", placed, want)
	}
	if len(plan.Accepted) != 0 || len(plan.Rejected) != 0 {
		t.Fatalf("expected no request outcome, got accepted=%d rejected=%d", len(plan.Accepted), len(plan.Rejected))
	}
}

// TestTravelModel checks the documented travel estimates.
func TestTravelModel(t *testing.T) {
	a := &Task{Building: "A", Floor: 1}
	same := &Task{Building: "A", Floor: 1}
	sameFloorAbove := &Task{Building: "A", Floor: 4}
	otherBuilding := &Task{Building: "B", Floor: 1}
	far := &Task{Building: "H", Floor: 4}

	cases := []struct {
		name string
		a, b *Task
		want int
	}{
		{"same floor", a, same, 0},
		{"same building", a, sameFloorAbove, 3},
		{"adjacent building", a, otherBuilding, 1},
		{"capped", a, far, 10},
	}
	for _, c := range cases {
		if got := TravelMinutes(c.a, c.b); got != c.want {
			t.Errorf("%s: TravelMinutes = %d, want %d", c.name, got, c.want)
		}
	}
}

// TestAllocateAlpha checks the largest-remainder distribution on the worked
// example from the design discussion.
func TestAllocateAlpha(t *testing.T) {
	due := map[int64]int{1: 9600, 2: 18000, 3: 6750}
	common := map[int64]int{1: 1730, 2: 1730, 3: 680}
	alloc := AllocateAlpha(due, common, 10)

	want := map[int64]int{1: 3, 2: 5, 3: 2}
	sum := 0
	for id, n := range alloc {
		sum += n
		if n != want[id] {
			t.Errorf("residence %d: alloc = %d, want %d", id, n, want[id])
		}
	}
	if sum != 10 {
		t.Errorf("alloc sum = %d, want 10", sum)
	}
}

// TestScale runs the algorithm on the real seed layout: 20 residences,
// 5 floors, 8/8/3 buildings, apartments/rooms, common areas, one request per
// living unit, and 113 operator-days. It checks capacity and reports timing.
func TestScale(t *testing.T) {
	var residences []ResidenceInput
	var requests []RequestInput
	reqID := int64(1)
	floors := 5

	for r := int64(1); r <= 20; r++ {
		buildings := 3
		typ := UnitRoom
		unitsPerFloor := 15
		switch {
		case r <= 4:
			buildings, typ, unitsPerFloor = 8, UnitApart, 4
		case r <= 8:
			buildings, typ, unitsPerFloor = 8, UnitRoom, 15
		}

		var units []UnitInput
		next := r * 1_000_000
		for b := 0; b < buildings; b++ {
			building := string(rune('A' + b))
			for f := 0; f < floors; f++ {
				next++
				units = append(units, UnitInput{ID: next, Code: fmt.Sprintf("R%d%s%d-CORR", r, building, f), Building: building, Floor: f, Type: UnitCorridor})
				for u := 0; u < unitsPerFloor; u++ {
					next++
					unit := UnitInput{ID: next, Code: fmt.Sprintf("R%d%s%d-%d", r, building, f, u+1), Building: building, Floor: f, Type: typ, Due: true}
					units = append(units, unit)
					block := BlockMorning
					if reqID%2 == 0 {
						block = BlockAfternoon
					}
					requests = append(requests, RequestInput{RequestID: reqID, UnitID: unit.ID, Block: block})
					reqID++
				}
				if f == 0 || f == 2 || f == 4 {
					next++
					units = append(units, UnitInput{ID: next, Code: fmt.Sprintf("R%d%s%d-KITCH", r, building, f), Building: building, Floor: f, Type: UnitKitchen})
				}
				if f == 0 {
					next++
					units = append(units, UnitInput{ID: next, Code: fmt.Sprintf("R%d%s%d-LAUND", r, building, f), Building: building, Floor: f, Type: UnitLaundry})
				}
			}
		}
		residences = append(residences, ResidenceInput{ID: r, Units: units})
	}

	input := PlanInput{Residences: residences, Requests: requests, NMax: 113}
	start := time.Now()
	plan := BuildPlan(input)
	elapsed := time.Since(start)

	for _, s := range plan.Shifts {
		if s.Effective() > ShiftCapacity {
			t.Fatalf("shift %d/%s effective=%d > %d", s.Residence, s.Block, s.Effective(), ShiftCapacity)
		}
	}

	if len(plan.Shifts) > 2*input.NMax {
		t.Fatalf("shifts=%d > 2*NMax=%d", len(plan.Shifts), 2*input.NMax)
	}
	if len(plan.OverBudget) != 0 {
		t.Fatalf("over budget residences = %v", plan.OverBudget)
	}
	placed := 0
	for _, s := range plan.Shifts {
		for _, task := range s.Tasks {
			if task.IsCommon() {
				placed++
			}
		}
	}
	if want := countCommonUnits(input); placed != want {
		t.Fatalf("common placed = %d, want %d", placed, want)
	}
	if len(plan.Accepted)+len(plan.Rejected) != len(input.Requests) {
		t.Fatalf("accepted(%d)+rejected(%d) != requests(%d)",
			len(plan.Accepted), len(plan.Rejected), len(input.Requests))
	}
	rejected := make(map[int64]struct{}, len(plan.Rejected))
	for _, id := range plan.Rejected {
		rejected[id] = struct{}{}
	}
	for _, id := range plan.NoCapacity {
		if _, ok := rejected[id]; !ok {
			t.Fatalf("request %d marked no_capacity but not rejected", id)
		}
		if got := plan.RejectReasons[id]; got != RejectNoCapacity {
			t.Fatalf("request %d reason = %q, want %q", id, got, RejectNoCapacity)
		}
	}
	if len(plan.NoCapacity) == 0 {
		t.Fatal("expected cap-forced rejections in the stress scenario")
	}

	t.Logf("scale: %d requests, %d shifts, %d accepted, %d rejected (%d no_capacity), %v",
		len(requests), len(plan.Shifts), len(plan.Accepted), len(plan.Rejected), len(plan.NoCapacity), elapsed)
}

// dbSeedResidence mirrors the campus Rabat seed layout: five floors, a corridor
// on every floor, a kitchen on floors 0/2/4 and exactly one laundry for the
// whole residence.
func dbSeedResidence(resID int64, buildings, unitsPerFloor int, typ UnitType) []UnitInput {
	units := make([]UnitInput, 0)
	next := resID * 1_000_000
	for b := 0; b < buildings; b++ {
		building := string(rune('A' + b))
		for f := 0; f < 5; f++ {
			next++
			units = append(units, UnitInput{
				ID: next, Code: fmt.Sprintf("R%d%s%d-CORR", resID, building, f),
				Building: building, Floor: f, Type: UnitCorridor,
			})
			for u := 0; u < unitsPerFloor; u++ {
				next++
				units = append(units, UnitInput{
					ID: next, Code: fmt.Sprintf("R%d%s%d-%d", resID, building, f, u+1),
					Building: building, Floor: f, Type: typ, Due: true,
				})
			}
			if f == 0 || f == 2 || f == 4 {
				next++
				units = append(units, UnitInput{
					ID: next, Code: fmt.Sprintf("R%d%s%d-KITCH", resID, building, f),
					Building: building, Floor: f, Type: UnitKitchen,
				})
			}
		}
	}
	next++
	units = append(units, UnitInput{
		ID: next, Code: fmt.Sprintf("R%dA0-LAUND", resID),
		Building: "A", Floor: 0, Type: UnitLaundry,
	})
	return units
}

// dbSeedInput rebuilds the real campus Rabat composition (820 common units,
// 1730 common minutes for residences 1-8, 680 for residences 9-20).
func dbSeedInput(withRequests bool) PlanInput {
	var residences []ResidenceInput
	var requests []RequestInput
	reqID := int64(1)

	for r := int64(1); r <= 20; r++ {
		buildings, unitsPerFloor, typ := 3, 15, UnitRoom
		switch {
		case r <= 4:
			buildings, unitsPerFloor, typ = 8, 4, UnitApart
		case r <= 8:
			buildings, unitsPerFloor, typ = 8, 15, UnitRoom
		}
		units := dbSeedResidence(r, buildings, unitsPerFloor, typ)
		residences = append(residences, ResidenceInput{ID: r, Units: units})

		if !withRequests {
			continue
		}
		for _, u := range units {
			if u.Type.IsCommon() {
				continue
			}
			block := BlockMorning
			if reqID%2 == 0 {
				block = BlockAfternoon
			}
			requests = append(requests, RequestInput{RequestID: reqID, UnitID: u.ID, Block: block})
			reqID++
		}
	}

	return PlanInput{Residences: residences, Requests: requests, NMax: 113}
}

// TestBalancedBlocks is the non-regression test for the morning-block collapse.
// With the real layout and no requests, every residence must end up with valid
// shifts (effective >= MinShiftFill) and balanced morning/afternoon counts, and
// both blocks must be used.
func TestBalancedBlocks(t *testing.T) {
	input := dbSeedInput(false)
	plan := BuildPlan(input)

	placed := 0
	byResidence := make(map[int64][]*Shift)
	for _, s := range plan.Shifts {
		byResidence[s.Residence] = append(byResidence[s.Residence], s)
		for _, task := range s.Tasks {
			if task.IsCommon() {
				placed++
			}
		}
		if s.Effective() > ShiftCapacity {
			t.Errorf("residence %d/%s effective=%d > %d", s.Residence, s.Block, s.Effective(), ShiftCapacity)
		}
	}
	if want := countCommonUnits(input); placed != want {
		t.Fatalf("common placed = %d, want %d", placed, want)
	}

	for _, res := range input.Residences {
		morning, afternoon := 0, 0
		for _, s := range byResidence[res.ID] {
			if s.Effective() < MinShiftFill {
				t.Errorf("residence %d: %s shift effective=%d < %d",
					res.ID, s.Block, s.Effective(), MinShiftFill)
			}
			if s.Block == BlockMorning {
				morning++
			} else {
				afternoon++
			}
		}
		if diff := morning - afternoon; diff > 1 || diff < -1 {
			t.Errorf("residence %d: unbalanced blocks morning=%d afternoon=%d",
				res.ID, morning, afternoon)
		}
		if morning == 0 || afternoon == 0 {
			t.Errorf("residence %d: missing block (morning=%d afternoon=%d)",
				res.ID, morning, afternoon)
		}
	}
}

// demandScene builds one residence whose fixed demand is entirely in the
// afternoon (24 rooms, 720 min) and whose common areas total 230 min. With a
// budget of 4 half-day shifts, the scheduler must give the afternoon enough
// shifts for every request and put the common areas in the morning.
func demandScene() PlanInput {
	var units []UnitInput
	next := int64(0)
	add := func(code string, typ UnitType, due bool) int64 {
		next++
		units = append(units, UnitInput{
			ID: next, Code: code, Building: "A", Floor: 0, Type: typ, Due: due,
		})
		return next
	}

	// 90 + 90 + 50 = 230 common minutes (9 units).
	for i := 0; i < 6; i++ {
		add(fmt.Sprintf("C%d", i), UnitCorridor, false)
	}
	for i := 0; i < 2; i++ {
		add(fmt.Sprintf("K%d", i), UnitKitchen, false)
	}
	add("L0", UnitLaundry, false)

	// 24 rooms x 30 = 720 fixed minutes, all requested in the afternoon.
	requests := make([]RequestInput, 0, 24)
	for i := 0; i < 24; i++ {
		id := add(fmt.Sprintf("R%d", i), UnitRoom, true)
		requests = append(requests, RequestInput{
			RequestID: int64(i + 1), UnitID: id, Block: BlockAfternoon,
		})
	}

	return PlanInput{
		Residences: []ResidenceInput{{ID: 1, Units: units}},
		Requests:   requests,
		NMax:       3, // 3 operators = 6 half-day slots
	}
}

// TestDemandAwareBlockAllocation checks the core rule: fixed requests get the
// capacity they need in their own block, and flexible common areas go to the
// block with spare room instead of stealing capacity from those requests.
func TestDemandAwareBlockAllocation(t *testing.T) {
	input := demandScene()
	plan := BuildPlan(input)

	if len(plan.Accepted) != 24 || len(plan.Rejected) != 0 {
		t.Fatalf("accepted=%d rejected=%d, want 24/0", len(plan.Accepted), len(plan.Rejected))
	}

	morning, afternoon := 0, 0
	commonMorning, commonAfternoon := 0, 0
	for _, s := range plan.Shifts {
		if s.Effective() > ShiftCapacity {
			t.Fatalf("shift %s effective=%d > %d", s.Block, s.Effective(), ShiftCapacity)
		}
		if s.Effective() < MinShiftFill {
			t.Errorf("shift %s effective=%d < %d", s.Block, s.Effective(), MinShiftFill)
		}
		if s.Block == BlockMorning {
			morning++
		} else {
			afternoon++
		}
		for _, task := range s.Tasks {
			if task.IsCommon() {
				if s.Block == BlockMorning {
					commonMorning++
				} else {
					commonAfternoon++
				}
			}
		}
	}

	if morning != 1 || afternoon != 3 {
		t.Errorf("blocks morning=%d afternoon=%d, want 1/3", morning, afternoon)
	}
	if commonMorning != 9 || commonAfternoon != 0 {
		t.Errorf("common units morning=%d afternoon=%d, want 9/0", commonMorning, commonAfternoon)
	}
}

func shiftForPair(res int64, block Block, slot int) *Shift {
	return &Shift{Residence: res, Block: block, OperatorSlot: slot}
}

// TestPairShiftsPrefersSameResidence checks that intra-residence pairs are
// formed first and only the leftovers cross residences.
func TestPairShiftsPrefersSameResidence(t *testing.T) {
	shifts := []*Shift{
		shiftForPair(1, BlockMorning, 1),
		shiftForPair(1, BlockMorning, 2),
		shiftForPair(1, BlockAfternoon, 1),
		shiftForPair(2, BlockMorning, 1),
		shiftForPair(2, BlockAfternoon, 1),
		shiftForPair(2, BlockAfternoon, 2),
	}

	pairs, singles := PairShifts(shifts)
	if len(pairs) != 3 || len(singles) != 0 {
		t.Fatalf("pairs=%d singles=%d, want 3/0", len(pairs), len(singles))
	}
	if pairs[0].Morning.Residence != 1 || pairs[0].Afternoon.Residence != 1 {
		t.Errorf("pair 0 = %d/%d, want 1/1", pairs[0].Morning.Residence, pairs[0].Afternoon.Residence)
	}
	if pairs[1].Morning.Residence != 2 || pairs[1].Afternoon.Residence != 2 {
		t.Errorf("pair 1 = %d/%d, want 2/2", pairs[1].Morning.Residence, pairs[1].Afternoon.Residence)
	}
	if pairs[2].Morning.Residence != 1 || pairs[2].Afternoon.Residence != 2 {
		t.Errorf("pair 2 = %d/%d, want 1/2", pairs[2].Morning.Residence, pairs[2].Afternoon.Residence)
	}
}

// TestPairShiftsLeavesOddShiftSingle checks the half-day fallback.
func TestPairShiftsLeavesOddShiftSingle(t *testing.T) {
	shifts := []*Shift{
		shiftForPair(1, BlockMorning, 1),
		shiftForPair(1, BlockMorning, 2),
		shiftForPair(1, BlockAfternoon, 1),
	}

	pairs, singles := PairShifts(shifts)
	if len(pairs) != 1 || len(singles) != 1 {
		t.Fatalf("pairs=%d singles=%d, want 1/1", len(pairs), len(singles))
	}
	if singles[0].Block != BlockMorning {
		t.Errorf("single block = %s, want morning", singles[0].Block)
	}
}

// TestGlobalPairingBalance checks that the real layout with no requests ends
// with an equal number of morning and afternoon shifts, fully paired.
func TestGlobalPairingBalance(t *testing.T) {
	input := dbSeedInput(false)
	plan := BuildPlan(input)

	morning, afternoon := 0, 0
	placed := 0
	for _, s := range plan.Shifts {
		if s.Block == BlockMorning {
			morning++
		} else {
			afternoon++
		}
		for _, task := range s.Tasks {
			if task.IsCommon() {
				placed++
			}
		}
	}
	if morning != afternoon {
		t.Fatalf("morning=%d afternoon=%d, want equal", morning, afternoon)
	}
	if want := countCommonUnits(input); placed != want {
		t.Fatalf("common placed = %d, want %d", placed, want)
	}

	pairs, singles := PairShifts(plan.Shifts)
	if len(singles) != 0 {
		t.Fatalf("singles=%d, want 0", len(singles))
	}
	if len(pairs) != morning {
		t.Fatalf("pairs=%d, want %d", len(pairs), morning)
	}
}

// TestRebalanceMovesUnusedOperatorDays checks step F: when one residence gets
// no operator-day while another has unused budget, the unused day is moved so
// the requests are accepted.
func TestRebalanceMovesUnusedOperatorDays(t *testing.T) {
	var r1, r2 []UnitInput
	next := int64(0)
	add := func(dst *[]UnitInput, code string) int64 {
		next++
		*dst = append(*dst, UnitInput{
			ID: next, Code: code, Building: "A", Floor: 0, Type: UnitRoom, Due: true,
		})
		return next
	}

	var requests []RequestInput
	for i := 0; i < 8; i++ {
		id := add(&r1, fmt.Sprintf("R1-%d", i))
		requests = append(requests, RequestInput{
			RequestID: int64(i + 1), UnitID: id, Block: BlockAfternoon,
		})
	}
	for i := 0; i < 40; i++ {
		add(&r2, fmt.Sprintf("R2-%d", i))
	}

	// R1: 8 rooms = 240 requested minutes. R2: 40 rooms = 1200 due but no
	// requests. Alpha gives both operator-days to R2, so without rebalancing R1
	// accepts nothing.
	input := PlanInput{
		Residences: []ResidenceInput{{ID: 1, Units: r1}, {ID: 2, Units: r2}},
		Requests:   requests,
		NMax:       2,
	}

	plan := BuildPlan(input)
	if len(plan.Accepted) != 8 {
		t.Fatalf("accepted=%d, want 8", len(plan.Accepted))
	}
	if len(plan.Rejected) != 0 {
		t.Fatalf("rejected=%d, want 0", len(plan.Rejected))
	}
	if len(plan.NoCapacity) != 0 {
		t.Fatalf("no_capacity=%d, want 0", len(plan.NoCapacity))
	}
}

// TestExplicitRejectReasons checks that requests invalid before packing are
// rejected with the reason supplied by the caller.
func TestExplicitRejectReasons(t *testing.T) {
	input := scene()
	input.Requests[0].RejectReason = RejectStayEnded
	input.Requests[1].RejectReason = RejectExpired

	plan := BuildPlan(input)

	want := map[int64]string{
		input.Requests[0].RequestID: RejectStayEnded,
		input.Requests[1].RequestID: RejectExpired,
	}
	for id, reason := range want {
		if got := plan.RejectReasons[id]; got != reason {
			t.Errorf("request %d reason = %q, want %q", id, got, reason)
		}
	}
	for _, id := range plan.Accepted {
		if _, invalid := want[id]; invalid {
			t.Errorf("invalid request %d was accepted", id)
		}
	}
}

// TestWeeklyCoverage mirrors the Python week: six working days, every due
// living unit asking for a cleaning, daily common areas, and the rolling
// due/cleaned state. It is a parity floor, not the exact Python trace: Python
// draws random events (so large residences are not fully requested every day)
// and uses a demand-aware morning/afternoon allocation, while this test
// requests every due unit and alternates the blocks deterministically.
func TestWeeklyCoverage(t *testing.T) {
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
	accepted := 0
	validShifts := 0
	totalShifts := 0
	requestID := int64(1)
	start := time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC) // Monday

	for day := 0; day < 6; day++ { // Sunday is day 7 and stays common-only.
		residences := make([]ResidenceInput, 0, len(base.Residences))
		requests := make([]RequestInput, 0)
		requestUnit := make(map[int64]int64)
		for _, res := range base.Residences {
			units := make([]UnitInput, 0, len(res.Units))
			for _, unit := range res.Units {
				unit.Due = due[unit.ID]
				units = append(units, unit)
				if unit.Type.IsCommon() || !due[unit.ID] {
					continue
				}
				block := BlockMorning
				if requestID%2 == 0 {
					block = BlockAfternoon
				}
				requests = append(requests, RequestInput{
					RequestID: requestID, UnitID: unit.ID, Block: block,
				})
				requestUnit[requestID] = unit.ID
				requestID++
			}
			residences = append(residences, ResidenceInput{ID: res.ID, Units: units})
		}

		input := PlanInput{
			Date:       start.AddDate(0, 0, day),
			Residences: residences,
			Requests:   requests,
			NMax:       113,
		}
		plan := BuildPlan(input)
		if len(plan.OverBudget) != 0 {
			t.Fatalf("day %d: over budget = %v", day+1, plan.OverBudget)
		}
		placedCommon := 0
		for _, shift := range plan.Shifts {
			totalShifts++
			if shift.Effective() >= MinShiftFill {
				validShifts++
			}
			for _, task := range shift.Tasks {
				if task.IsCommon() {
					placedCommon++
				}
			}
		}
		if placedCommon != commonTotal {
			t.Fatalf("day %d: common placed = %d, want %d", day+1, placedCommon, commonTotal)
		}
		for _, id := range plan.Accepted {
			accepted++
			due[requestUnit[id]] = false
		}
	}

	coverage := float64(accepted) / float64(livingTotal)
	validRatio := float64(validShifts) / float64(totalShifts)
	t.Logf("weekly: %d/%d living accepted (%.1f%% coverage), %d valid shifts (%.1f%%)",
		accepted, livingTotal, coverage*100, validShifts, validRatio*100)
	if coverage < 0.92 {
		t.Fatalf("weekly coverage = %.1f%%, want >= 92%%", coverage*100)
	}
	if validRatio < 0.95 {
		t.Fatalf("weekly valid shifts = %.1f%%, want >= 95%%", validRatio*100)
	}
}

// TestDailyCoverage measures a realistic day: one living request every seven
// units plus the daily common areas. This is the Go counterpart of the Python
// coverage measurement, not the all-units-at-once stress scenario.
func TestDailyCoverage(t *testing.T) {
	all := dbSeedInput(true)
	requests := make([]RequestInput, 0, len(all.Requests)/7+1)
	for i, req := range all.Requests {
		if i%7 == 0 {
			requests = append(requests, req)
		}
	}
	input := all
	input.Requests = requests

	plan := BuildPlan(input)
	if len(plan.OverBudget) != 0 {
		t.Fatalf("over budget = %v", plan.OverBudget)
	}

	placedCommon := 0
	validShifts := 0
	for _, s := range plan.Shifts {
		if s.Effective() >= MinShiftFill {
			validShifts++
		}
		for _, task := range s.Tasks {
			if task.IsCommon() {
				placedCommon++
			}
		}
	}
	commonTotal := countCommonUnits(input)
	if placedCommon != commonTotal {
		t.Fatalf("common placed = %d, want %d", placedCommon, commonTotal)
	}

	coverage := float64(len(plan.Accepted)) / float64(len(input.Requests))
	validRatio := float64(validShifts) / float64(len(plan.Shifts))
	byReason := make(map[string]int)
	for _, id := range plan.Rejected {
		byReason[plan.RejectReasons[id]]++
	}
	t.Logf("daily: %d requests, %d accepted, %d rejected (%.1f%% coverage), %d shifts, %d valid (%.1f%%), %d common, reasons=%v",
		len(input.Requests), len(plan.Accepted), len(plan.Rejected), coverage*100,
		len(plan.Shifts), validShifts, validRatio*100, placedCommon, byReason)

	// This deterministic single-day demand is a regression floor. The weekly
	// coverage test above is the closer comparison to the Python reference.
	if coverage < 0.90 {
		t.Fatalf("coverage = %.1f%%, want >= 90%%", coverage*100)
	}
	if validRatio < 0.95 {
		t.Fatalf("valid shifts = %.1f%%, want >= 95%%", validRatio*100)
	}
}

// TestSundayIsCommonOnly checks that a Sunday plan ignores living demand and
// only places mandatory common areas.
func TestSundayIsCommonOnly(t *testing.T) {
	input := scene()
	input.Date = time.Date(2026, time.December, 6, 0, 0, 0, 0, time.UTC) // Sunday

	plan := BuildPlan(input)

	if len(plan.Accepted) != 0 {
		t.Fatalf("accepted=%d living requests on Sunday, want 0", len(plan.Accepted))
	}
	placed := 0
	for _, s := range plan.Shifts {
		for _, task := range s.Tasks {
			if task.IsCommon() {
				placed++
			}
		}
	}
	if want := countCommonUnits(input); placed != want {
		t.Fatalf("common placed = %d, want %d", placed, want)
	}
	for _, id := range plan.Rejected {
		if got := plan.RejectReasons[id]; got != RejectNoShift {
			t.Errorf("request %d reason = %q, want %q", id, got, RejectNoShift)
		}
	}
}

// TestSundayAllowSundayAcceptsLiving checks that demo mode can lift the
// common-only Sunday rule without changing the packing algorithm.
func TestSundayAllowSundayAcceptsLiving(t *testing.T) {
	input := scene()
	input.Date = time.Date(2026, time.December, 6, 0, 0, 0, 0, time.UTC) // Sunday
	input.AllowSunday = true

	plan := BuildPlan(input)

	if len(plan.Accepted) == 0 {
		t.Fatal("accepted=0 living requests on Sunday with AllowSunday, want > 0")
	}
}

// TestMissingOperatorForCommonIsOverBudget checks that a residence with common
// areas but no half-day makes the plan infeasible instead of silently leaving
// its common areas out. Three common shifts for one operator (two half-days)
// cannot fit.
func TestMissingOperatorForCommonIsOverBudget(t *testing.T) {
	mk := func(id int64) ResidenceInput {
		return ResidenceInput{ID: id, Units: []UnitInput{{
			ID: id * 10, Code: fmt.Sprintf("R%d-K", id), Building: "A", Floor: 0, Type: UnitKitchen,
		}}}
	}
	input := PlanInput{
		Residences: []ResidenceInput{mk(1), mk(2), mk(3)},
		NMax:       1,
	}
	plan := BuildPlan(input)
	if len(plan.OverBudget) == 0 {
		t.Fatal("over budget = [], want at least one infeasible residence")
	}
}

// TestOverBudgetResidence checks that a residence whose mandatory common areas
// do not fit in its operator-days is reported instead of silently producing an
// unwritable plan.
func TestOverBudgetResidence(t *testing.T) {
	var units []UnitInput
	next := int64(0)
	add := func(code string, typ UnitType) {
		next++
		units = append(units, UnitInput{
			ID: next, Code: code, Building: "A", Floor: 0, Type: typ,
		})
	}
	for i := 0; i < 20; i++ {
		add(fmt.Sprintf("K%d", i), UnitKitchen) // 20 * 45 = 900
	}
	add("L0", UnitLaundry) // +50
	add("L1", UnitLaundry) // +50 = 1000 min

	input := PlanInput{
		Residences: []ResidenceInput{{ID: 1, Units: units}},
		NMax:       1,
	}
	plan := BuildPlan(input)

	if len(plan.OverBudget) != 1 || plan.OverBudget[0] != 1 {
		t.Fatalf("over budget = %v, want [1]", plan.OverBudget)
	}
	if len(plan.Shifts) <= 2*input.NMax {
		t.Fatalf("shifts=%d, expected more than 2*NMax=%d", len(plan.Shifts), 2*input.NMax)
	}
}

// canonical renders a plan as a stable string for determinism checks.
func canonical(plan Plan) string {
	var b strings.Builder
	for _, s := range plan.Shifts {
		fmt.Fprintf(&b, "%d|%s|%d:", s.Residence, s.Block, s.OperatorSlot)
		for _, task := range s.Tasks {
			fmt.Fprintf(&b, "%s,", task.UnitCode)
		}
		b.WriteString("\n")
	}
	return b.String()
}
