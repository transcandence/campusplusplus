package scheduler

import "sort"

func placeForMerge(shifts []*Shift, task *Task, exclude *Shift) (*Shift, bool) {
	var best *Shift
	bestTravel := 0
	bestFill := 0
	found := false

	for _, s := range shifts {
		if s == exclude || s.Empty() {
			continue
		}
		if task.RequestID != nil && s.Block != task.Block {
			continue
		}
		tr, ok := sortedFit(s, task)
		if !ok {
			continue
		}
		fill := s.Fill()
		if !found || tr < bestTravel || (tr == bestTravel && fill > bestFill) {
			best, bestTravel, bestFill, found = s, tr, fill, true
		}
	}
	if !found {
		return nil, false
	}
	best.Tasks = append(best.Tasks, task)
	sortTasks(best.Tasks)
	return best, true
}

func EnforceValidDays(plan []*Shift) ([]*Shift, []*Task) {
	byResidence := make(map[int64][]*Shift)
	order := make([]int64, 0)
	for _, s := range plan {
		if _, ok := byResidence[s.Residence]; !ok {
			order = append(order, s.Residence)
		}
		byResidence[s.Residence] = append(byResidence[s.Residence], s)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })

	result := make([]*Shift, 0, len(plan))
	rejected := make([]*Task, 0)

	for _, residence := range order {
		shifts, dropped := consolidateResidence(byResidence[residence])
		result = append(result, shifts...)
		rejected = append(rejected, dropped...)
	}

	return result, rejected
}

func consolidateResidence(shifts []*Shift) ([]*Shift, []*Task) {
	maxMorning, maxAfternoon := 0, 0
	for _, s := range shifts {
		if s.Block == BlockMorning {
			maxMorning++
		} else {
			maxAfternoon++
		}
	}

	merged, rejected := mergeUnderfilled(shifts)
	merged = repairFill(merged)
	balanceBlocks(merged, maxMorning, maxAfternoon)
	return merged, rejected
}

func mergeUnderfilled(shifts []*Shift) ([]*Shift, []*Task) {
	morning := make([]*Shift, 0, len(shifts))
	afternoon := make([]*Shift, 0, len(shifts))
	for _, s := range shifts {
		if s.Block == BlockMorning {
			morning = append(morning, s)
		} else {
			afternoon = append(afternoon, s)
		}
	}

	rejected := make([]*Task, 0)

	for _, group := range [][]*Shift{morning, afternoon} {
		under := make([]*Shift, 0)
		for _, s := range group {
			if !s.Empty() && s.Effective() < MinShiftFill {
				under = append(under, s)
			}
		}
		sort.SliceStable(under, func(i, j int) bool {
			return under[i].Effective() < under[j].Effective()
		})

		for _, source := range under {
			pending := append([]*Task(nil), source.Tasks...)
			source.Tasks = nil
			for _, task := range pending {
				if _, ok := placeForMerge(shifts, task, source); ok {
					continue
				}
				if task.IsCommon() {
					source.Tasks = append(source.Tasks, task)
				} else {
					rejected = append(rejected, task)
				}
			}
			if !source.Empty() {
				sortTasks(source.Tasks)
			}
		}
	}

	out := make([]*Shift, 0, len(shifts))
	for _, s := range shifts {
		if s.Empty() {
			continue
		}
		sortTasks(s.Tasks)
		out = append(out, s)
	}
	return out, rejected
}

func repairFill(shifts []*Shift) []*Shift {
	for {
		low := lowestUnderfilled(shifts)
		if low == nil {
			break
		}
		if !moveTaskInto(low, shifts) {
			break
		}
	}

	out := shifts[:0]
	for _, s := range shifts {
		if s.Empty() {
			continue
		}
		sortTasks(s.Tasks)
		out = append(out, s)
	}
	return out
}

func lowestUnderfilled(shifts []*Shift) *Shift {
	var low *Shift
	for _, s := range shifts {
		if s.Empty() || s.Effective() >= MinShiftFill {
			continue
		}
		if low == nil || s.Effective() < low.Effective() {
			low = s
		}
	}
	return low
}

func moveTaskInto(low *Shift, shifts []*Shift) bool {
	bestGain := 0
	var bestDonor *Shift
	var bestTask *Task

	for _, donor := range shifts {
		if donor == low || donor.Empty() {
			continue
		}
		for _, task := range donor.Tasks {
			if task.RequestID != nil && task.Block != low.Block {
				continue
			}
			if after := effectiveWithout(donor, task); after > 0 && after < MinShiftFill {
				continue
			}
			if gain := gainIfAdded(low, task); gain > bestGain {
				bestGain = gain
				bestDonor = donor
				bestTask = task
			}
		}
	}

	if bestTask == nil {
		return false
	}
	removeTask(bestDonor, bestTask)
	low.Tasks = append(low.Tasks, bestTask)
	sortTasks(low.Tasks)
	return true
}

func gainIfAdded(s *Shift, task *Task) int {
	if _, ok := sortedFit(s, task); !ok {
		return -1
	}
	trial := append(append([]*Task(nil), s.Tasks...), task)
	sortTasks(trial)
	return fillOf(trial) + travelOf(trial) - s.Effective()
}

func effectiveWithout(s *Shift, target *Task) int {
	trial := make([]*Task, 0, len(s.Tasks))
	for _, task := range s.Tasks {
		if task != target {
			trial = append(trial, task)
		}
	}
	sortTasks(trial)
	return fillOf(trial) + travelOf(trial)
}

func balanceBlocks(shifts []*Shift, maxMorning, maxAfternoon int) {
	total := len(shifts)
	if total == 0 {
		return
	}

	fixedMorning, fixedAfternoon := 0, 0
	free := make([]*Shift, 0, total)
	for _, s := range shifts {
		if block, ok := livingBlock(s); ok {
			s.Block = block
			if block == BlockMorning {
				fixedMorning++
			} else {
				fixedAfternoon++
			}
			continue
		}
		free = append(free, s)
	}

	lo := fixedMorning
	hi := total - fixedAfternoon
	if maxMorning < hi {
		hi = maxMorning
	}
	if minMorning := total - maxAfternoon; minMorning > lo {
		lo = minMorning
	}
	target := (total + 1) / 2
	if target < lo {
		target = lo
	}
	if target > hi {
		target = hi
	}
	needMorning := target - fixedMorning
	if needMorning < 0 {
		needMorning = 0
	}
	if needMorning > len(free) {
		needMorning = len(free)
	}

	for i, s := range free {
		if i < needMorning {
			s.Block = BlockMorning
		} else {
			s.Block = BlockAfternoon
		}
	}

	morning, afternoon := 0, 0
	for _, s := range shifts {
		for _, task := range s.Tasks {
			task.Block = s.Block
		}
		if s.Block == BlockMorning {
			morning++
			s.OperatorSlot = morning
		} else {
			afternoon++
			s.OperatorSlot = afternoon
		}
	}
}

func livingBlock(s *Shift) (Block, bool) {
	for _, task := range s.Tasks {
		if task.RequestID != nil {
			return task.Block, true
		}
	}
	return "", false
}
