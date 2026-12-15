package scheduler

import "sort"

func sortedFit(shift *Shift, task *Task) (int, bool) {
	trial := make([]*Task, 0, len(shift.Tasks)+1)
	trial = append(trial, shift.Tasks...)
	trial = append(trial, task)
	sortTasks(trial)
	tr := travelOf(trial)
	if fillOf(trial)+tr > ShiftCapacity {
		return 0, false
	}
	return tr, true
}

func insertTask(shifts []*Shift, task *Task) (*Shift, bool) {
	var best *Shift
	bestTravel := 0
	bestFill := 0
	found := false

	for _, s := range shifts {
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

func PackResidenceBlocks(
	residenceID int64,
	living []*Task,
	common []*Task,
	nMorning, nAfternoon int,
) (shifts []*Shift, rejected []*Task) {
	if nMorning < 0 {
		nMorning = 0
	}
	if nAfternoon < 0 {
		nAfternoon = 0
	}

	commonMinutes := 0
	for _, t := range common {
		commonMinutes += t.Duration
	}

	shifts = make([]*Shift, 0, nMorning+nAfternoon)
	for i := 0; i < nMorning; i++ {
		shifts = append(shifts, &Shift{Block: BlockMorning, Residence: residenceID, OperatorSlot: i + 1})
	}
	for i := 0; i < nAfternoon; i++ {
		shifts = append(shifts, &Shift{Block: BlockAfternoon, Residence: residenceID, OperatorSlot: i + 1})
	}

	livingCap := (nMorning+nAfternoon)*ShiftCapacity - commonMinutes
	if livingCap < 0 {
		livingCap = 0
	}
	orderedLiving := append([]*Task(nil), living...)
	sortTasks(orderedLiving)
	livingPlaced := 0
	for _, t := range orderedLiving {
		if livingPlaced+t.Duration > livingCap {
			rejected = append(rejected, t)
			continue
		}
		if _, ok := insertTask(shifts, t); ok {
			livingPlaced += t.Duration
		} else {
			rejected = append(rejected, t)
		}
	}

	orderedCommon := append([]*Task(nil), common...)
	sort.SliceStable(orderedCommon, func(i, j int) bool {
		if orderedCommon[i].Duration != orderedCommon[j].Duration {
			return orderedCommon[i].Duration > orderedCommon[j].Duration
		}
		return orderedCommon[i].UnitCode < orderedCommon[j].UnitCode
	})
	for _, ct := range orderedCommon {
		if _, ok := insertCommon(shifts, ct); ok {
			continue
		}
		if displaceForCommon(shifts, ct, &rejected) {
			continue
		}
		block := lighterBlock(shifts)
		extra := &Shift{Block: block, Residence: residenceID, OperatorSlot: len(shifts) + 1}
		extra.Tasks = append(extra.Tasks, ct)
		shifts = append(shifts, extra)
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

func insertCommon(shifts []*Shift, task *Task) (*Shift, bool) {
	order := [2]Block{BlockMorning, BlockAfternoon}
	if blockSpare(shifts, BlockAfternoon) > blockSpare(shifts, BlockMorning) {
		order[0], order[1] = BlockAfternoon, BlockMorning
	}
	for _, block := range order {
		if s, ok := insertTaskInBlock(shifts, task, block); ok {
			return s, true
		}
	}
	return nil, false
}

func blockSpare(shifts []*Shift, block Block) int {
	spare := 0
	for _, s := range shifts {
		if s.Block != block {
			continue
		}
		if room := ShiftCapacity - s.Effective(); room > 0 {
			spare += room
		}
	}
	return spare
}

func insertTaskInBlock(shifts []*Shift, task *Task, block Block) (*Shift, bool) {
	var best *Shift
	bestTravel := 0
	bestFill := 0
	found := false

	for _, s := range shifts {
		if s.Block != block {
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

func displaceForCommon(shifts []*Shift, common *Task, rejected *[]*Task) bool {
	for _, s := range shifts {
		victims := livingVictims(s)
		for _, victim := range victims {
			removeTask(s, victim)
			if _, ok := insertCommon(shifts, common); ok {
				if _, ok := insertTask(shifts, victim); !ok {
					*rejected = append(*rejected, victim)
				}
				return true
			}
			s.Tasks = append(s.Tasks, victim)
			sortTasks(s.Tasks)
		}
	}
	return false
}

func livingVictims(s *Shift) []*Task {
	victims := make([]*Task, 0, len(s.Tasks))
	for _, t := range s.Tasks {
		if !t.IsCommon() {
			victims = append(victims, t)
		}
	}
	sort.SliceStable(victims, func(i, j int) bool {
		if victims[i].Duration != victims[j].Duration {
			return victims[i].Duration < victims[j].Duration
		}
		return victims[i].UnitCode < victims[j].UnitCode
	})
	return victims
}

func removeTask(s *Shift, target *Task) {
	for i, t := range s.Tasks {
		if t == target {
			s.Tasks = append(s.Tasks[:i], s.Tasks[i+1:]...)
			return
		}
	}
}

func lighterBlock(shifts []*Shift) Block {
	morning, afternoon := 0, 0
	for _, s := range shifts {
		if s.Empty() {
			continue
		}
		if s.Block == BlockMorning {
			morning++
		} else {
			afternoon++
		}
	}
	if afternoon < morning {
		return BlockAfternoon
	}
	return BlockMorning
}
