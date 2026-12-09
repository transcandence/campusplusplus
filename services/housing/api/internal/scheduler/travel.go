package scheduler

import "sort"

// travelCap is the maximum walking time between two consecutive tasks.
const travelCap = 10

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// buildingIndex maps a single-letter building code to its alphabet index.
// Empty or unexpected codes map to 0 so the estimate degrades gracefully.
func buildingIndex(code string) int {
	if code == "" {
		return 0
	}
	return int(code[0])
}

// TravelMinutes estimates the walking time between two consecutive tasks.
//
//   - same building: 1 minute per floor difference;
//   - different building: 1 minute per building + 1 minute per floor;
//   - capped at 10 minutes.
func TravelMinutes(a, b *Task) int {
	if a == nil || b == nil {
		return 0
	}
	floorDelta := absInt(a.Floor - b.Floor)
	if a.Building == b.Building {
		return minInt(travelCap, floorDelta)
	}
	buildingDelta := absInt(buildingIndex(a.Building) - buildingIndex(b.Building))
	return minInt(travelCap, buildingDelta+floorDelta)
}

// travelOf sums the walking time of an ordered task list.
func travelOf(tasks []*Task) int {
	total := 0
	for i := 1; i < len(tasks); i++ {
		total += TravelMinutes(tasks[i-1], tasks[i])
	}
	return total
}

// fillOf sums the durations of an ordered task list.
func fillOf(tasks []*Task) int {
	total := 0
	for _, t := range tasks {
		total += t.Duration
	}
	return total
}

// sortTasks orders tasks deterministically by building, floor and unit code.
// It mutates the slice in place. Stable so equal keys keep insertion order.
func sortTasks(tasks []*Task) {
	sort.SliceStable(tasks, func(i, j int) bool {
		return taskLess(tasks[i], tasks[j])
	})
}

func taskLess(a, b *Task) bool {
	if a.Building != b.Building {
		return a.Building < b.Building
	}
	if a.Floor != b.Floor {
		return a.Floor < b.Floor
	}
	return a.UnitCode < b.UnitCode
}
