package scheduler

import "sort"

// AllocateAlpha distributes nMax operator-days across residences.
//
// Each residence receives a share alpha proportional to its backlog:
//
//	alpha(k) = (dueMinutes(k) + commonMinutes(k)) / total
//
// The integer part is granted first; the remaining operator-days go to the
// residences with the largest fractional remainder. Ties are broken by larger
// common time, then by smaller residence id, so the result is deterministic.
func AllocateAlpha(dueMinutes, commonMinutes map[int64]int, nMax int) map[int64]int {
	alloc := make(map[int64]int, len(dueMinutes)+len(commonMinutes))
	if nMax <= 0 {
		return alloc
	}

	ids := residenceIDs(dueMinutes, commonMinutes)
	if len(ids) == 0 {
		return alloc
	}

	weight := make(map[int64]int, len(ids))
	total := 0
	for _, id := range ids {
		w := dueMinutes[id] + commonMinutes[id]
		weight[id] = w
		total += w
	}
	if total <= 0 {
		return alloc
	}

	// Integer part per residence.
	used := 0
	for _, id := range ids {
		n := weight[id] * nMax / total
		alloc[id] = n
		used += n
	}

	// Largest remainders for the leftover operator-days.
	remaining := nMax - used
	ranked := make([]int64, len(ids))
	copy(ranked, ids)
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		fa := (weight[a] * nMax) % total
		fb := (weight[b] * nMax) % total
		if fa != fb {
			return fa > fb
		}
		if commonMinutes[a] != commonMinutes[b] {
			return commonMinutes[a] > commonMinutes[b]
		}
		return a < b
	})
	for i := 0; i < remaining && i < len(ranked); i++ {
		alloc[ranked[i]]++
	}

	return alloc
}

// residenceIDs returns the sorted union of the keys of both maps.
func residenceIDs(dueMinutes, commonMinutes map[int64]int) []int64 {
	seen := make(map[int64]struct{}, len(dueMinutes)+len(commonMinutes))
	ids := make([]int64, 0, len(dueMinutes)+len(commonMinutes))
	for id := range dueMinutes {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	for id := range commonMinutes {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}
