package scheduler

import "sort"

// balanceGlobally relabels common-only shifts so that, across the whole plan,
// the number of morning and afternoon shifts differs by at most one. It never
// touches a shift that carries a living task and never makes a residence's own
// morning/afternoon split worse.
//
// This is what turns per-residence 2/1 splits (56 morning / 44 afternoon on the
// Rabat layout) into a campus-wide 50/50, so global pairing can form full
// operator-days.
func balanceGlobally(shifts []*Shift) {
	if len(shifts) < 2 {
		return
	}

	byResidence := make(map[int64][]*Shift)
	residenceIDs := make([]int64, 0)
	for _, s := range shifts {
		if _, ok := byResidence[s.Residence]; !ok {
			residenceIDs = append(residenceIDs, s.Residence)
		}
		byResidence[s.Residence] = append(byResidence[s.Residence], s)
	}
	sort.Slice(residenceIDs, func(i, j int) bool { return residenceIDs[i] < residenceIDs[j] })

	for {
		morning, afternoon := 0, 0
		for _, s := range shifts {
			if s.Block == BlockMorning {
				morning++
			} else {
				afternoon++
			}
		}

		switch {
		case morning-afternoon > 1:
			if !flipCommonShift(byResidence, residenceIDs, BlockMorning, BlockAfternoon) {
				renumberBlocks(shifts)
				return
			}
		case afternoon-morning > 1:
			if !flipCommonShift(byResidence, residenceIDs, BlockAfternoon, BlockMorning) {
				renumberBlocks(shifts)
				return
			}
		default:
			renumberBlocks(shifts)
			return
		}
	}
}

// flipCommonShift moves one common-only shift from `from` to `to`, only in a
// residence where `from` currently has strictly more shifts than `to`. That
// keeps the residence within |morning-afternoon| <= 1 when it already was.
func flipCommonShift(
	byResidence map[int64][]*Shift,
	residenceIDs []int64,
	from, to Block,
) bool {
	for _, id := range residenceIDs {
		fromCount, toCount := 0, 0
		var candidate *Shift
		for _, s := range byResidence[id] {
			switch s.Block {
			case from:
				fromCount++
				if candidate == nil {
					if _, hasLiving := livingBlock(s); !hasLiving {
						candidate = s
					}
				}
			case to:
				toCount++
			}
		}
		if candidate == nil || fromCount <= toCount {
			continue
		}
		candidate.Block = to
		for _, task := range candidate.Tasks {
			task.Block = to
		}
		return true
	}
	return false
}

// renumberBlocks rebuilds operator slots per residence and block.
func renumberBlocks(shifts []*Shift) {
	byResidence := make(map[int64][]*Shift)
	residenceIDs := make([]int64, 0)
	for _, s := range shifts {
		if _, ok := byResidence[s.Residence]; !ok {
			residenceIDs = append(residenceIDs, s.Residence)
		}
		byResidence[s.Residence] = append(byResidence[s.Residence], s)
	}
	sort.Slice(residenceIDs, func(i, j int) bool { return residenceIDs[i] < residenceIDs[j] })

	for _, id := range residenceIDs {
		morning, afternoon := 0, 0
		for _, s := range byResidence[id] {
			if s.Block == BlockMorning {
				morning++
				s.OperatorSlot = morning
			} else {
				afternoon++
				s.OperatorSlot = afternoon
			}
		}
	}
}
