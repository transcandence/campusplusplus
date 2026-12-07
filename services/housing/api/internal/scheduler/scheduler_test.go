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

	t.Logf("scale: %d requests, %d shifts, %d accepted, %d rejected, %v",
		len(requests), len(plan.Shifts), len(plan.Accepted), len(plan.Rejected), elapsed)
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
