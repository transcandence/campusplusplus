package scheduler

import "sort"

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

func buildingIndex(code string) int {
	if code == "" {
		return 0
	}
	return int(code[0])
}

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

func travelOf(tasks []*Task) int {
	total := 0
	for i := 1; i < len(tasks); i++ {
		total += TravelMinutes(tasks[i-1], tasks[i])
	}
	return total
}

func fillOf(tasks []*Task) int {
	total := 0
	for _, t := range tasks {
		total += t.Duration
	}
	return total
}

func sortTasks(tasks []*Task) {
	sort.SliceStable(
		tasks,
		func(i, j int) bool {
			return taskLess(tasks[i], tasks[j])
		},
	)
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
