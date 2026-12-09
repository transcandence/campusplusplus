package scheduler

import "sort"

// Pair is one morning shift and one afternoon shift worked by the same
// operator on the same day. Global pairing may pair shifts from two different
// residences; the only constraint is that both belong to the same campus,
// which is guaranteed because a plan is built per campus.
type Pair struct {
	Morning   *Shift
	Afternoon *Shift
}

// PairShifts pairs morning and afternoon shifts across the whole plan. It
// first pairs shifts of the same residence (slot by slot), then pairs the
// leftovers across residences. Shifts that cannot be paired are returned as
// singles, so an odd block count never breaks the plan.
func PairShifts(shifts []*Shift) (pairs []Pair, singles []*Shift) {
	byResidence := make(map[int64][2][]*Shift)
	residenceIDs := make([]int64, 0)

	for _, s := range shifts {
		if _, ok := byResidence[s.Residence]; !ok {
			residenceIDs = append(residenceIDs, s.Residence)
		}
		g := byResidence[s.Residence]
		if s.Block == BlockMorning {
			g[0] = append(g[0], s)
		} else {
			g[1] = append(g[1], s)
		}
		byResidence[s.Residence] = g
	}
	sort.Slice(residenceIDs, func(i, j int) bool { return residenceIDs[i] < residenceIDs[j] })

	var leftoverMorning, leftoverAfternoon []*Shift
	for _, id := range residenceIDs {
		g := byResidence[id]
		sortShiftList(g[0])
		sortShiftList(g[1])

		n := minInt(len(g[0]), len(g[1]))
		for i := 0; i < n; i++ {
			pairs = append(pairs, Pair{Morning: g[0][i], Afternoon: g[1][i]})
		}
		leftoverMorning = append(leftoverMorning, g[0][n:]...)
		leftoverAfternoon = append(leftoverAfternoon, g[1][n:]...)
	}

	n := minInt(len(leftoverMorning), len(leftoverAfternoon))
	for i := 0; i < n; i++ {
		pairs = append(pairs, Pair{Morning: leftoverMorning[i], Afternoon: leftoverAfternoon[i]})
	}
	singles = append(singles, leftoverMorning[n:]...)
	singles = append(singles, leftoverAfternoon[n:]...)
	sortShiftList(singles)

	return pairs, singles
}

// sortShiftList orders shifts deterministically for pairing.
func sortShiftList(shifts []*Shift) {
	sort.SliceStable(shifts, func(i, j int) bool {
		if shifts[i].Residence != shifts[j].Residence {
			return shifts[i].Residence < shifts[j].Residence
		}
		if shifts[i].Block != shifts[j].Block {
			return shifts[i].Block < shifts[j].Block
		}
		if shifts[i].OperatorSlot != shifts[j].OperatorSlot {
			return shifts[i].OperatorSlot < shifts[j].OperatorSlot
		}
		return firstTaskCode(shifts[i]) < firstTaskCode(shifts[j])
	})
}

func firstTaskCode(s *Shift) string {
	if len(s.Tasks) == 0 {
		return ""
	}
	return s.Tasks[0].UnitCode
}
