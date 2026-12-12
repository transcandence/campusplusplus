package service

import (
	"errors"
	"testing"
	"time"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestTodayUsesServiceTimezoneAndDateOnly(t *testing.T) {
	loc, err := time.LoadLocation("Africa/Casablanca")
	if err != nil {
		t.Fatalf("load timezone: %v", err)
	}
	// 2026-12-12 00:30 in Casablanca is still 2026-12-11 in UTC.
	s := &Stays{
		loc: loc,
		now: func() time.Time {
			return time.Date(2026, time.December, 12, 0, 30, 0, 0, loc)
		},
	}

	if got, want := s.today(), date(2026, time.December, 12); !got.Equal(want) {
		t.Fatalf("today = %s, want %s", got, want)
	}
}

func TestValidateCheckInWindow(t *testing.T) {
	start := date(2026, time.December, 10)
	end := date(2026, time.December, 15)

	cases := []struct {
		name  string
		today time.Time
		code  string
	}{
		{name: "before start", today: date(2026, time.December, 9), code: "stay_not_started"},
		{name: "on start date", today: start},
		{name: "inside window", today: date(2026, time.December, 12)},
		{name: "day before end", today: date(2026, time.December, 14)},
		{name: "on end date", today: end, code: "stay_ended"},
		{name: "after end", today: date(2026, time.December, 16), code: "stay_ended"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateCheckInWindow(&model.Stay{StartDate: start, EndDate: end}, tc.today)
			if tc.code == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			assertAppErrorCode(t, err, tc.code)
		})
	}
}

func TestValidateCheckOutWindow(t *testing.T) {
	start := date(2026, time.December, 10)
	end := date(2026, time.December, 15)
	stay := &model.Stay{StartDate: start, EndDate: end}

	if err := validateCheckOutWindow(stay, date(2026, time.December, 9)); err == nil {
		t.Fatal("expected stay_not_started before start date")
	} else {
		assertAppErrorCode(t, err, "stay_not_started")
	}

	if err := validateCheckOutWindow(stay, start); err != nil {
		t.Fatalf("check-out on start date: %v", err)
	}
	if err := validateCheckOutWindow(stay, date(2026, time.December, 20)); err != nil {
		t.Fatalf("late check-out: %v", err)
	}
}

func TestValidateCreateRequiresStrictlyIncreasingDates(t *testing.T) {
	start := date(2026, time.December, 10)

	if err := validateCreate(model.CreateStayParams{
		StudentID:  1,
		DormUnitID: 1,
		StartDate:  start,
		EndDate:    start,
	}); err == nil {
		t.Fatal("expected zero-length stay to be rejected")
	} else {
		assertAppErrorCode(t, err, "before_start_date")
	}

	if err := validateCreate(model.CreateStayParams{
		StudentID:  1,
		DormUnitID: 1,
		StartDate:  start,
		EndDate:    start.AddDate(0, 0, 1),
	}); err != nil {
		t.Fatalf("valid stay rejected: %v", err)
	}
}

func assertAppErrorCode(t *testing.T, err error, want string) {
	t.Helper()
	var appErr *model.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %v, want AppError", err)
	}
	if appErr.Code != want {
		t.Fatalf("code = %q, want %q", appErr.Code, want)
	}
}
