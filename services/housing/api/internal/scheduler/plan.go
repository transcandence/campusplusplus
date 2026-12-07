package scheduler

import "sort"

// BuildPlan computes one day's cleaning plan.
//
// It allocates operator-days across residences with the alpha rule, packs each
// residence (living first, common in the holes), then merges under-filled
// shifts. Common areas are mandatory: a residence with common area always gets
// at least one operator-day when the budget allows.
func BuildPlan(input PlanInput) Plan {
	plan := Plan{
		Shifts:   make([]*Shift, 0),
		Accepted: make([]int64, 0),
		Rejected: make([]int64, 0),
	}
	if input.NMax <= 0 || len(input.Residences) == 0 {
		plan.Rejected = requestIDs(input.Requests)
		return plan
	}

	// Index units by id and by residence.
	unitsByID := make(map[int64]UnitInput)
	unitResidence := make(map[int64]int64)
	unitsByResidence := make(map[int64][]UnitInput)
	resIDs := make([]int64, 0, len(input.Residences))
	for _, res := range input.Residences {
		resIDs = append(resIDs, res.ID)
		for _, u := range res.Units {
			unitsByID[u.ID] = u
			unitResidence[u.ID] = res.ID
			unitsByResidence[res.ID] = append(unitsByResidence[res.ID], u)
		}
	}
	sort.Slice(resIDs, func(i, j int) bool { return resIDs[i] < resIDs[j] })

	requestsByResidence := make(map[int64][]RequestInput)
	for _, req := range input.Requests {
		if _, ok := unitsByID[req.UnitID]; !ok {
			continue
		}
		res := unitResidence[req.UnitID]
		requestsByResidence[res] = append(requestsByResidence[res], req)
	}

	// Backlog (due living minutes) and daily common minutes per residence.
	dueMinutes := make(map[int64]int, len(input.Residences))
	commonMinutes := make(map[int64]int, len(input.Residences))
	for _, res := range input.Residences {
		for _, u := range res.Units {
			if u.Type.IsCommon() {
				commonMinutes[res.ID] += DurationFor(u.Type)
			} else if u.Due {
				dueMinutes[res.ID] += DurationFor(u.Type)
			}
		}
	}

	alloc := AllocateAlpha(dueMinutes, commonMinutes, input.NMax)
	ensureCommonCoverage(alloc, commonMinutes, input.NMax)

	for _, resID := range resIDs {
		n := alloc[resID]
		if n <= 0 {
			continue
		}

		commonTasks := make([]*Task, 0)
		for _, u := range unitsByResidence[resID] {
			if !u.Type.IsCommon() {
				continue
			}
			commonTasks = append(commonTasks, &Task{
				Block:     BlockMorning,
				Residence: resID,
				UnitID:    u.ID,
				UnitCode:  u.Code,
				Building:  u.Building,
				Floor:     u.Floor,
				UnitType:  u.Type,
				Duration:  DurationFor(u.Type),
			})
		}

		livingTasks := make([]*Task, 0, len(requestsByResidence[resID]))
		for _, req := range requestsByResidence[resID] {
			u := unitsByID[req.UnitID]
			requestID := req.RequestID
			livingTasks = append(livingTasks, &Task{
				Block:     req.Block,
				Residence: resID,
				UnitID:    u.ID,
				UnitCode:  u.Code,
				Building:  u.Building,
				Floor:     u.Floor,
				UnitType:  u.Type,
				Duration:  DurationFor(u.Type),
				RequestID: &requestID,
			})
		}

		shifts, _ := PackResidence(resID, livingTasks, commonTasks, n, n)
		merged, _ := EnforceValidDays(shifts)
		plan.Shifts = append(plan.Shifts, merged...)
	}

	// Accepted = requests present in a shift; the rest are rejected.
	accepted := make(map[int64]struct{})
	for _, s := range plan.Shifts {
		for _, t := range s.Tasks {
			if t.RequestID != nil {
				accepted[*t.RequestID] = struct{}{}
			}
		}
	}
	for _, req := range input.Requests {
		if _, ok := accepted[req.RequestID]; ok {
			plan.Accepted = append(plan.Accepted, req.RequestID)
		} else {
			plan.Rejected = append(plan.Rejected, req.RequestID)
		}
	}
	sort.Slice(plan.Accepted, func(i, j int) bool { return plan.Accepted[i] < plan.Accepted[j] })
	sort.Slice(plan.Rejected, func(i, j int) bool { return plan.Rejected[i] < plan.Rejected[j] })

	return plan
}

// ensureCommonCoverage grants one operator-day to every residence that has
// common areas but received none, taking it from the largest allocation.
// It is deterministic (sorted residences, largest donor first).
func ensureCommonCoverage(alloc, commonMinutes map[int64]int, nMax int) {
	if nMax <= 0 {
		return
	}
	ids := residenceIDs(alloc, commonMinutes)
	for {
		var receiver int64
		receiverSet := false
		for _, id := range ids {
			if commonMinutes[id] > 0 && alloc[id] == 0 {
				receiver = id
				receiverSet = true
				break
			}
		}
		if !receiverSet {
			return
		}

		donor := int64(0)
		donorN := 1
		for _, id := range ids {
			if id == receiver {
				continue
			}
			if alloc[id] > donorN {
				donor, donorN = id, alloc[id]
			}
		}
		if donor == 0 {
			return // no operator to move
		}
		alloc[donor]--
		alloc[receiver]++
	}
}

// requestIDs returns the request ids of the input, sorted.
func requestIDs(requests []RequestInput) []int64 {
	ids := make([]int64, 0, len(requests))
	for _, r := range requests {
		ids = append(ids, r.RequestID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}
