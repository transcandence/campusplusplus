package scheduler

import (
	"sort"
	"time"
)

const maxHalfDayMoves = 40

func BuildPlan(input PlanInput) Plan {
	if input.NMax <= 0 || len(input.Residences) == 0 {
		requests := campusRequests(input)
		plan := Plan{
			Shifts:        make([]*Shift, 0),
			Accepted:      make([]int64, 0),
			Rejected:      make([]int64, 0),
			NoCapacity:    make([]int64, 0),
			RejectReasons: make(map[int64]string),
			OverBudget:    make([]int64, 0),
		}
		plan.Rejected = requestIDs(requests)
		for _, req := range requests {
			if req.RejectReason != "" {
				plan.RejectReasons[req.RequestID] = req.RejectReason
			}
		}
		if input.NMax <= 0 {
			plan.NoCapacity = append(plan.NoCapacity, plan.Rejected...)
			for _, id := range plan.Rejected {
				if _, ok := plan.RejectReasons[id]; !ok {
					plan.RejectReasons[id] = RejectNoCapacity
				}
			}
		}
		return plan
	}

	c := newPlanContext(input)
	morning, afternoon := c.initialHalfDayAlloc(input.NMax)
	c.optimizeHalfDays(morning, afternoon, maxHalfDayMoves)

	plan := c.buildHalfDays(morning, afternoon)
	if len(plan.NoCapacity) == 0 {
		return plan
	}

	noCapacityBefore := len(plan.NoCapacity)
	moves, capReached := c.reallocateSurplus(morning, afternoon, 2*input.NMax)
	if moves == 0 {
		plan.NoCapacityBefore = noCapacityBefore
		return plan
	}

	final := c.buildHalfDays(morning, afternoon)
	if len(final.NoCapacity) > noCapacityBefore ||
		len(final.OverBudget) > len(plan.OverBudget) {
		plan.NoCapacityBefore = noCapacityBefore
		return plan
	}
	final.NoCapacityBefore = noCapacityBefore
	final.Phase2Moves = moves
	final.Phase2CapReached = capReached
	return final
}

type planContext struct {
	input               PlanInput
	resIDs              []int64
	unitsByID           map[int64]UnitInput
	unitResidence       map[int64]int64
	unitsByResidence    map[int64][]UnitInput
	requestsByResidence map[int64][]RequestInput
	requests            []RequestInput
	dueMinutes          map[int64]int
	commonMinutes       map[int64]int

	livingTasksByResidence map[int64][]*Task
	commonTasksByResidence map[int64][]*Task
	commonCount            map[int64]int
	evalCache              map[residenceEvalKey]residenceEval
}

type residenceEvalKey struct {
	residence int64
	morning   int
	afternoon int
}

type residenceEval struct {
	accepted     int
	commonPlaced int
	underfilled  int
	shifts       int
	overBudget   bool
}

func newPlanContext(input PlanInput) *planContext {
	c := &planContext{
		input:                  input,
		unitsByID:              make(map[int64]UnitInput),
		unitResidence:          make(map[int64]int64),
		unitsByResidence:       make(map[int64][]UnitInput),
		requestsByResidence:    make(map[int64][]RequestInput),
		dueMinutes:             make(map[int64]int, len(input.Residences)),
		commonMinutes:          make(map[int64]int, len(input.Residences)),
		livingTasksByResidence: make(map[int64][]*Task),
		commonTasksByResidence: make(map[int64][]*Task),
		commonCount:            make(map[int64]int),
		evalCache:              make(map[residenceEvalKey]residenceEval),
	}

	sunday := input.Date.Weekday() == time.Sunday
	for _, res := range input.Residences {
		c.resIDs = append(c.resIDs, res.ID)
		for _, u := range res.Units {
			c.unitsByID[u.ID] = u
			c.unitResidence[u.ID] = res.ID
			c.unitsByResidence[res.ID] = append(c.unitsByResidence[res.ID], u)
			if u.Type.IsCommon() {
				c.commonMinutes[res.ID] += DurationFor(u.Type)
			} else if u.Due && !sunday {
				c.dueMinutes[res.ID] += DurationFor(u.Type)
			}
		}
	}
	sort.Slice(c.resIDs, func(i, j int) bool { return c.resIDs[i] < c.resIDs[j] })

	for _, req := range input.Requests {
		if _, ok := c.unitsByID[req.UnitID]; !ok {
			continue
		}
		c.requests = append(c.requests, req)
		if req.RejectReason != "" {
			continue
		}
		if sunday {
			continue
		}
		res := c.unitResidence[req.UnitID]
		c.requestsByResidence[res] = append(c.requestsByResidence[res], req)
	}

	for _, resID := range c.resIDs {
		commonTasks := make([]*Task, 0)
		for _, unit := range c.unitsByResidence[resID] {
			if !unit.Type.IsCommon() {
				continue
			}
			commonTasks = append(commonTasks, &Task{
				Block:     BlockMorning,
				Residence: resID,
				UnitID:    unit.ID,
				UnitCode:  unit.Code,
				Building:  unit.Building,
				Floor:     unit.Floor,
				UnitType:  unit.Type,
				Duration:  DurationFor(unit.Type),
			})
		}
		c.commonTasksByResidence[resID] = commonTasks
		c.commonCount[resID] = len(commonTasks)

		livingTasks := make([]*Task, 0, len(c.requestsByResidence[resID]))
		for _, req := range c.requestsByResidence[resID] {
			unit := c.unitsByID[req.UnitID]
			requestID := req.RequestID
			livingTasks = append(livingTasks, &Task{
				Block:     req.Block,
				Residence: resID,
				UnitID:    unit.ID,
				UnitCode:  unit.Code,
				Building:  unit.Building,
				Floor:     unit.Floor,
				UnitType:  unit.Type,
				Duration:  DurationFor(unit.Type),
				RequestID: &requestID,
			})
		}
		c.livingTasksByResidence[resID] = livingTasks
	}

	return c
}

func (c *planContext) commonHalfDaysNeeded(resID int64) int {
	if c.commonCount[resID] == 0 {
		return 0
	}
	shifts, _ := PackResidenceBlocks(resID, nil, c.commonTasksByResidence[resID], 0, 0)
	return len(shifts)
}

func (c *planContext) initialHalfDayAlloc(nMax int) (morning, afternoon map[int64]int) {
	morning = AllocateAlpha(c.dueMinutes, c.commonMinutes, nMax)
	afternoon = make(map[int64]int, len(morning))
	for id, n := range morning {
		afternoon[id] = n
	}
	c.ensureCommonHalfDays(morning, afternoon)
	return morning, afternoon
}

func (c *planContext) ensureCommonHalfDays(morning, afternoon map[int64]int) {
	minDays := make(map[int64]int, len(c.resIDs))
	for _, id := range c.resIDs {
		minDays[id] = c.commonHalfDaysNeeded(id)
	}

	for {
		var receiver int64
		for _, id := range c.resIDs {
			if morning[id]+afternoon[id] < minDays[id] {
				receiver = id
				break
			}
		}
		if receiver == 0 {
			return
		}

		donor := int64(0)
		donorSurplus := 0
		for _, id := range c.resIDs {
			if id == receiver {
				continue
			}
			if surplus := morning[id] + afternoon[id] - minDays[id]; surplus > donorSurplus {
				donor, donorSurplus = id, surplus
			}
		}
		if donor == 0 {
			return
		}

		if morning[donor] >= afternoon[donor] && morning[donor] > 0 {
			morning[donor]--
			morning[receiver]++
			continue
		}
		if afternoon[donor] > 0 {
			afternoon[donor]--
			afternoon[receiver]++
			continue
		}
		if morning[donor] > 0 {
			morning[donor]--
			morning[receiver]++
			continue
		}
		return
	}
}

func (c *planContext) evaluateResidence(resID int64, morning, afternoon int) residenceEval {
	key := residenceEvalKey{residence: resID, morning: morning, afternoon: afternoon}
	if eval, ok := c.evalCache[key]; ok {
		return eval
	}

	shifts, _ := PackResidenceBlocks(
		resID,
		c.livingTasksByResidence[resID],
		c.commonTasksByResidence[resID],
		morning,
		afternoon,
	)
	eval := residenceEval{
		shifts:     len(shifts),
		overBudget: len(shifts) > morning+afternoon,
	}
	merged, _ := EnforceValidDays(shifts)
	for _, shift := range merged {
		if shift.Effective() < MinShiftFill {
			eval.underfilled++
		}
		for _, task := range shift.Tasks {
			if task.RequestID != nil {
				eval.accepted++
			} else {
				eval.commonPlaced++
			}
		}
	}
	if eval.overBudget {
		eval.accepted -= 1_000_000
	}
	c.evalCache[key] = eval
	return eval
}

func (c *planContext) allocationScore(morning, afternoon map[int64]int) (accepted, underfilled int) {
	for _, id := range c.resIDs {
		eval := c.evaluateResidence(id, morning[id], afternoon[id])
		accepted += eval.accepted
		underfilled += eval.underfilled
	}
	return accepted, underfilled
}

func (c *planContext) optimizeHalfDays(morning, afternoon map[int64]int, maxMoves int) {
	minDays := make(map[int64]int, len(c.resIDs))
	for _, id := range c.resIDs {
		minDays[id] = c.commonHalfDaysNeeded(id)
	}

	accepted, underfilled := c.allocationScore(morning, afternoon)

	for move := 0; move < maxMoves; move++ {
		bestAccepted, bestUnderfilled := accepted, underfilled
		bestHalf := Block("")
		var bestDonor, bestReceiver int64

		tryMove := func(half Block, donor, receiver int64) {
			alloc := morning
			if half == BlockAfternoon {
				alloc = afternoon
			}
			if alloc[donor] <= 0 {
				return
			}
			if morning[donor]+afternoon[donor]-1 < minDays[donor] {
				return
			}

			oldDonor := c.evaluateResidence(donor, morning[donor], afternoon[donor])
			oldReceiver := c.evaluateResidence(receiver, morning[receiver], afternoon[receiver])

			alloc[donor]--
			alloc[receiver]++
			newDonor := c.evaluateResidence(donor, morning[donor], afternoon[donor])
			newReceiver := c.evaluateResidence(receiver, morning[receiver], afternoon[receiver])
			alloc[donor]++
			alloc[receiver]--

			deltaAccepted := newDonor.accepted + newReceiver.accepted -
				oldDonor.accepted - oldReceiver.accepted
			deltaUnderfilled := newDonor.underfilled + newReceiver.underfilled -
				oldDonor.underfilled - oldReceiver.underfilled

			// Over-budget states are not valid candidates.
			if newDonor.overBudget || newReceiver.overBudget {
				return
			}

			candidateAccepted := accepted + deltaAccepted
			candidateUnderfilled := underfilled + deltaUnderfilled
			better := candidateAccepted > bestAccepted ||
				(candidateAccepted == bestAccepted && candidateUnderfilled < bestUnderfilled)
			if better {
				bestAccepted = candidateAccepted
				bestUnderfilled = candidateUnderfilled
				bestHalf = half
				bestDonor = donor
				bestReceiver = receiver
			}
		}

		for _, half := range []Block{BlockMorning, BlockAfternoon} {
			for _, donor := range c.resIDs {
				for _, receiver := range c.resIDs {
					if donor == receiver {
						continue
					}
					tryMove(half, donor, receiver)
				}
			}
		}

		if bestHalf == "" {
			return
		}

		alloc := morning
		if bestHalf == BlockAfternoon {
			alloc = afternoon
		}
		alloc[bestDonor]--
		alloc[bestReceiver]++
		accepted, underfilled = bestAccepted, bestUnderfilled
	}
}

func (c *planContext) buildHalfDays(morning, afternoon map[int64]int) Plan {
	plan := Plan{
		Shifts:        make([]*Shift, 0),
		Accepted:      make([]int64, 0),
		Rejected:      make([]int64, 0),
		NoCapacity:    make([]int64, 0),
		RejectReasons: make(map[int64]string),
		OverBudget:    make([]int64, 0),
	}
	noCapacity := make(map[int64]struct{})

	for _, resID := range c.resIDs {
		nMorning, nAfternoon := morning[resID], afternoon[resID]
		if nMorning+nAfternoon == 0 {
			if c.commonMinutes[resID] > 0 {
				plan.OverBudget = append(plan.OverBudget, resID)
			}
			for _, req := range c.requestsByResidence[resID] {
				noCapacity[req.RequestID] = struct{}{}
			}
			continue
		}

		shifts, packRejected := PackResidenceBlocks(
			resID,
			c.livingTasksByResidence[resID],
			c.commonTasksByResidence[resID],
			nMorning,
			nAfternoon,
		)
		if len(shifts) > nMorning+nAfternoon {
			plan.OverBudget = append(plan.OverBudget, resID)
		}
		for _, task := range packRejected {
			if task.RequestID != nil {
				noCapacity[*task.RequestID] = struct{}{}
			}
		}

		merged, _ := EnforceValidDays(shifts)
		plan.Shifts = append(plan.Shifts, merged...)
	}

	balanceGlobally(plan.Shifts)

	accepted := make(map[int64]struct{})
	for _, shift := range plan.Shifts {
		for _, task := range shift.Tasks {
			if task.RequestID != nil {
				accepted[*task.RequestID] = struct{}{}
			}
		}
	}
	for _, req := range c.requests {
		if _, ok := accepted[req.RequestID]; ok {
			plan.Accepted = append(plan.Accepted, req.RequestID)
		} else {
			plan.Rejected = append(plan.Rejected, req.RequestID)
			if req.RejectReason != "" {
				plan.RejectReasons[req.RequestID] = req.RejectReason
			}
		}
	}
	sort.Slice(plan.Accepted, func(i, j int) bool { return plan.Accepted[i] < plan.Accepted[j] })
	sort.Slice(plan.Rejected, func(i, j int) bool { return plan.Rejected[i] < plan.Rejected[j] })

	for _, id := range plan.Rejected {
		if _, ok := noCapacity[id]; ok {
			plan.NoCapacity = append(plan.NoCapacity, id)
			plan.RejectReasons[id] = RejectNoCapacity
		} else if _, ok := plan.RejectReasons[id]; !ok {
			plan.RejectReasons[id] = RejectNoShift
		}
	}

	return plan
}

func requestIDs(requests []RequestInput) []int64 {
	ids := make([]int64, 0, len(requests))
	for _, r := range requests {
		ids = append(ids, r.RequestID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func campusRequests(input PlanInput) []RequestInput {
	known := make(map[int64]struct{})
	for _, res := range input.Residences {
		for _, unit := range res.Units {
			known[unit.ID] = struct{}{}
		}
	}
	out := make([]RequestInput, 0, len(input.Requests))
	for _, req := range input.Requests {
		if _, ok := known[req.UnitID]; ok {
			out = append(out, req)
		}
	}
	return out
}
