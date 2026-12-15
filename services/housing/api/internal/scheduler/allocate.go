package scheduler

import "sort"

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

	used := 0
	for _, id := range ids {
		n := weight[id] * nMax / total
		alloc[id] = n
		used += n
	}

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
