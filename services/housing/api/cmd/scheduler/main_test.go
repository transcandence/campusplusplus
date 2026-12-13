package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

// demoPlanInput is a minimal feasible plan: one common corridor, one operator.
func demoPlanInput() scheduler.PlanInput {
	return scheduler.PlanInput{
		Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC),
		Residences: []scheduler.ResidenceInput{{
			ID: 1,
			Units: []scheduler.UnitInput{{
				ID:       10,
				Code:     "1A0-CORR",
				Building: "A",
				Floor:    0,
				Type:     scheduler.UnitCorridor,
			}},
		}},
		NMax: 1,
	}
}

func TestPrintPlanToIncludesDetailedShiftsWhenVerbose(t *testing.T) {
	input := demoPlanInput()
	plan := scheduler.BuildPlan(input)

	var buf bytes.Buffer
	printPlanTo(&buf, input.Date, "rabat", input, plan, true)
	out := buf.String()

	for _, want := range []string{
		"Plan for 2026-12-09 (campus rabat)",
		"detailed shifts",
		"1A0-CORR",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("plan output missing %q:\n%s", want, out)
		}
	}
}

func TestPrintPlanToOmitsDetailedShiftsWhenNotVerbose(t *testing.T) {
	input := demoPlanInput()
	plan := scheduler.BuildPlan(input)

	var buf bytes.Buffer
	printPlanTo(&buf, input.Date, "rabat", input, plan, false)

	if strings.Contains(buf.String(), "detailed shifts") {
		t.Fatalf("non-verbose output unexpectedly contains detailed shifts:\n%s", buf.String())
	}
}

func TestWritePlanFile(t *testing.T) {
	input := demoPlanInput()
	plan := scheduler.BuildPlan(input)
	path := filepath.Join(t.TempDir(), "plan.txt")

	if err := writePlanFile(path, input.Date, "rabat", input, plan); err != nil {
		t.Fatalf("writePlanFile: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read plan file: %v", err)
	}
	out := string(data)
	for _, want := range []string{"Plan for 2026-12-09", "detailed shifts", "1A0-CORR"} {
		if !strings.Contains(out, want) {
			t.Fatalf("plan file missing %q:\n%s", want, out)
		}
	}
}

func TestPrintPlanToIncludesCommonBlockRatios(t *testing.T) {
	input := demoPlanInput()
	plan := scheduler.BuildPlan(input)

	var buf bytes.Buffer
	printPlanTo(&buf, input.Date, "rabat", input, plan, false)
	out := buf.String()

	for _, want := range []string{
		"common by block",
		"morning 1/1 (100.0%)",
		"afternoon 0/1 (0.0%)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("plan output missing %q:\n%s", want, out)
		}
	}
}

func TestPrintPlanToIncludesRejectedBlockRatios(t *testing.T) {
	input := scheduler.PlanInput{
		Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC),
		Residences: []scheduler.ResidenceInput{{
			ID: 1,
			Units: []scheduler.UnitInput{
				{ID: 1, Code: "1A0-1", Building: "A", Floor: 0, Type: scheduler.UnitRoom},
				{ID: 2, Code: "1A0-2", Building: "A", Floor: 0, Type: scheduler.UnitRoom},
			},
		}},
		Requests: []scheduler.RequestInput{
			{RequestID: 1, UnitID: 1, Block: scheduler.BlockMorning},
			{RequestID: 2, UnitID: 2, Block: scheduler.BlockAfternoon},
		},
		NMax: 0,
	}
	plan := scheduler.BuildPlan(input)

	var buf bytes.Buffer
	printPlanTo(&buf, input.Date, "rabat", input, plan, false)
	out := buf.String()

	for _, want := range []string{
		"slot demand",
		"morning 1/2 (50.0%)",
		"afternoon 1/2 (50.0%)",
		"rejected by slot",
		"morning 1/2 (50.0%)",
		"afternoon 1/2 (50.0%)",
		"reject rate",
		"morning 1/1 (100.0%)",
		"afternoon 1/1 (100.0%)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("plan output missing %q:\n%s", want, out)
		}
	}
}

func TestPrintPlanToIncludesPairingBreakdown(t *testing.T) {
	input := scheduler.PlanInput{
		Date: time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC),
		NMax: 1,
	}
	plan := scheduler.Plan{
		Shifts: []*scheduler.Shift{
			{Block: scheduler.BlockMorning, Residence: 1, OperatorSlot: 1},
			{Block: scheduler.BlockAfternoon, Residence: 1, OperatorSlot: 1},
		},
	}

	var buf bytes.Buffer
	printPlanTo(&buf, input.Date, "rabat", input, plan, false)
	out := buf.String()

	for _, want := range []string{
		"shifts by block : morning 1/2 (50.0%) | afternoon 1/2 (50.0%)",
		"pairs           : 1",
		"singles         : 0 (morning 0 / afternoon 0)",
		"operators       : 1 (1 full-day + 0 half-day)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("plan output missing %q:\n%s", want, out)
		}
	}
}

func TestNextCutoff(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "before cutoff",
			now:  time.Date(2026, time.December, 9, 6, 59, 0, 0, time.UTC),
			want: time.Date(2026, time.December, 9, 7, 0, 0, 0, time.UTC),
		},
		{
			name: "exactly cutoff",
			now:  time.Date(2026, time.December, 9, 7, 0, 0, 0, time.UTC),
			want: time.Date(2026, time.December, 10, 7, 0, 0, 0, time.UTC),
		},
		{
			name: "after cutoff",
			now:  time.Date(2026, time.December, 9, 7, 0, 1, 0, time.UTC),
			want: time.Date(2026, time.December, 10, 7, 0, 0, 0, time.UTC),
		},
		{
			name: "late evening",
			now:  time.Date(2026, time.December, 9, 23, 30, 0, 0, time.UTC),
			want: time.Date(2026, time.December, 10, 7, 0, 0, 0, time.UTC),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextCutoff(tc.now, time.UTC); !got.Equal(tc.want) {
				t.Fatalf("nextCutoff = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestNextCloseCutoff(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{
			name: "before close",
			now:  time.Date(2026, time.December, 9, 19, 54, 0, 0, time.UTC),
			want: time.Date(2026, time.December, 9, 19, 55, 0, 0, time.UTC),
		},
		{
			name: "exactly close",
			now:  time.Date(2026, time.December, 9, 19, 55, 0, 0, time.UTC),
			want: time.Date(2026, time.December, 10, 19, 55, 0, 0, time.UTC),
		},
		{
			name: "after close",
			now:  time.Date(2026, time.December, 9, 19, 55, 1, 0, time.UTC),
			want: time.Date(2026, time.December, 10, 19, 55, 0, 0, time.UTC),
		},
		{
			name: "midday",
			now:  time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC),
			want: time.Date(2026, time.December, 9, 19, 55, 0, 0, time.UTC),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextCloseCutoff(tc.now, time.UTC); !got.Equal(tc.want) {
				t.Fatalf("nextCloseCutoff = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestCatchUpCutoff(t *testing.T) {
	today := time.Date(2026, time.December, 9, 7, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		now  time.Time
		want time.Time
		ok   bool
	}{
		{
			name: "before cutoff",
			now:  time.Date(2026, time.December, 9, 6, 59, 0, 0, time.UTC),
		},
		{
			name: "exactly cutoff",
			now:  time.Date(2026, time.December, 9, 7, 0, 0, 0, time.UTC),
			want: today,
			ok:   true,
		},
		{
			name: "after cutoff",
			now:  time.Date(2026, time.December, 9, 10, 0, 0, 0, time.UTC),
			want: today,
			ok:   true,
		},
		{
			name: "end of catch-up window",
			now:  time.Date(2026, time.December, 9, 11, 59, 0, 0, time.UTC),
			want: today,
			ok:   true,
		},
		{
			name: "after catch-up window",
			now:  time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC),
		},
		{
			name: "late evening",
			now:  time.Date(2026, time.December, 9, 23, 0, 0, 0, time.UTC),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := catchUpCutoff(tc.now, time.UTC)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if ok && !got.Equal(tc.want) {
				t.Fatalf("catchUpCutoff = %s, want %s", got, tc.want)
			}
		})
	}
}
