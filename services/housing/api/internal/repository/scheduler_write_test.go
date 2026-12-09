package repository

import (
	"reflect"
	"testing"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

func TestPickOperatorsPrefersResidenceThenCampus(t *testing.T) {
	intraMorning := &scheduler.Shift{Residence: 1, Block: scheduler.BlockMorning}
	intraAfternoon := &scheduler.Shift{Residence: 1, Block: scheduler.BlockAfternoon}
	crossMorning := &scheduler.Shift{Residence: 1, Block: scheduler.BlockMorning}
	crossAfternoon := &scheduler.Shift{Residence: 2, Block: scheduler.BlockAfternoon}
	single := &scheduler.Shift{Residence: 2, Block: scheduler.BlockAfternoon}

	pairs := []scheduler.Pair{
		{Morning: intraMorning, Afternoon: intraAfternoon},
		{Morning: crossMorning, Afternoon: crossAfternoon},
	}
	byResidence := map[int64][]int64{1: {10}, 2: {20}}
	campusPool := []int64{10, 20, 30}

	pairOps, singleOps, err := pickOperators(pairs, []*scheduler.Shift{single}, byResidence, campusPool)
	if err != nil {
		t.Fatalf("pickOperators: %v", err)
	}
	if want := []int64{10, 20}; !reflect.DeepEqual(pairOps, want) {
		t.Errorf("pair operators = %v, want %v", pairOps, want)
	}
	if want := []int64{30}; !reflect.DeepEqual(singleOps, want) {
		t.Errorf("single operators = %v, want %v", singleOps, want)
	}
}

func TestPickOperatorsFailsWhenCampusPoolIsShort(t *testing.T) {
	morning := &scheduler.Shift{Residence: 1, Block: scheduler.BlockMorning}
	afternoon := &scheduler.Shift{Residence: 1, Block: scheduler.BlockAfternoon}
	pairs := []scheduler.Pair{
		{Morning: morning, Afternoon: afternoon},
		{Morning: morning, Afternoon: afternoon},
	}

	if _, _, err := pickOperators(pairs, nil, map[int64][]int64{1: {10}}, []int64{10}); err == nil {
		t.Fatal("pickOperators: expected an error when the campus pool is too small")
	}
}
