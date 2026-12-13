package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

func fixedService(now time.Time) *CleaningService {
	return &CleaningService{
		loc: time.UTC,
		now: func() time.Time { return now },
	}
}

func TestResolveScheduledDateBookingWindow(t *testing.T) {
	accepted := time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		now  time.Time
		want time.Time
		err  error
	}{
		{
			name: "before window",
			now:  time.Date(2026, time.December, 8, 19, 59, 0, 0, time.UTC),
			err:  model.ErrOutsideBookingWindow,
		},
		{
			name: "window opens",
			now:  time.Date(2026, time.December, 8, 20, 0, 0, 0, time.UTC),
			want: accepted,
		},
		{
			name: "last minute",
			now:  time.Date(2026, time.December, 8, 23, 59, 59, 0, time.UTC),
			want: accepted,
		},
		{
			name: "midnight closes",
			now:  time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC),
			err:  model.ErrOutsideBookingWindow,
		},
		{
			name: "early morning closed",
			now:  time.Date(2026, time.December, 9, 6, 59, 0, 0, time.UTC),
			err:  model.ErrOutsideBookingWindow,
		},
		{
			name: "daytime closed",
			now:  time.Date(2026, time.December, 9, 19, 59, 0, 0, time.UTC),
			err:  model.ErrOutsideBookingWindow,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fixedService(tc.now).resolveScheduledDate(nil)
			if !errors.Is(err, tc.err) {
				t.Fatalf("error = %v, want %v", err, tc.err)
			}
			if tc.err != nil {
				return
			}
			if !got.Equal(tc.want) {
				t.Fatalf("date = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestResolveScheduledDateExplicitDate(t *testing.T) {
	now := time.Date(2026, time.December, 8, 21, 0, 0, 0, time.UTC)
	tomorrow := time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC)
	other := time.Date(2026, time.December, 10, 0, 0, 0, 0, time.UTC)

	if got, err := fixedService(now).resolveScheduledDate(&tomorrow); err != nil || !got.Equal(tomorrow) {
		t.Fatalf("tomorrow: date=%s err=%v", got, err)
	}
	if _, err := fixedService(now).resolveScheduledDate(&other); !errors.Is(err, model.ErrNotTomorrow) {
		t.Fatalf("other date error = %v, want ErrNotTomorrow", err)
	}
}

// recordingRepo embeds the interface so the unused methods are promoted; only
// CreateFromActiveStay is called by these tests.
type recordingRepo struct {
	CleaningRepository
	date time.Time
}

func (r *recordingRepo) CreateFromActiveStay(
	_ context.Context,
	_ int64,
	date time.Time,
	_ model.CleaningSlot,
	_, _ int,
) (*model.CleaningRequest, error) {
	r.date = date
	return &model.CleaningRequest{ScheduledDate: date}, nil
}

func TestCreateCleaningRequestUsesTomorrowInWindow(t *testing.T) {
	repo := &recordingRepo{}
	svc := &CleaningService{
		repo: repo,
		loc:  time.UTC,
		now:  func() time.Time { return time.Date(2026, time.December, 8, 21, 0, 0, 0, time.UTC) },
	}

	got, err := svc.CreateCleaningRequest(context.Background(), 1, nil, model.CleaningSlotMorning)
	if err != nil {
		t.Fatalf("CreateCleaningRequest: %v", err)
	}
	want := time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC)
	if !got.ScheduledDate.Equal(want) || !repo.date.Equal(want) {
		t.Fatalf("scheduled date = %s (repo %s), want %s", got.ScheduledDate, repo.date, want)
	}
}

func TestCreateCleaningRequestRejectsOutsideWindowBeforeRepo(t *testing.T) {
	repo := &recordingRepo{}
	svc := &CleaningService{
		repo: repo,
		loc:  time.UTC,
		now:  func() time.Time { return time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC) },
	}

	_, err := svc.CreateCleaningRequest(context.Background(), 1, nil, model.CleaningSlotMorning)
	if !errors.Is(err, model.ErrOutsideBookingWindow) {
		t.Fatalf("error = %v, want ErrOutsideBookingWindow", err)
	}
	if !repo.date.IsZero() {
		t.Fatalf("repo was called with %s, want no call", repo.date)
	}
}

func TestCreateCleaningRequestRejectsSunday(t *testing.T) {
	// Saturday 21:00 -> target Sunday, which is common-only.
	svc := fixedService(time.Date(2026, time.December, 5, 21, 0, 0, 0, time.UTC))
	_, err := svc.CreateCleaningRequest(context.Background(), 1, nil, model.CleaningSlotMorning)
	if !errors.Is(err, model.ErrSundayNoLiving) {
		t.Fatalf("error = %v, want ErrSundayNoLiving", err)
	}
}

func TestCreateCleaningRequestDemoBooksToday(t *testing.T) {
	repo := &recordingRepo{}
	svc := &CleaningService{
		repo: repo,
		loc:  time.UTC,
		now:  func() time.Time { return time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC) },
		// Daytime would be outside the production window; demo targets today.
		demoBookForToday: true,
	}

	got, err := svc.CreateCleaningRequest(context.Background(), 1, nil, model.CleaningSlotMorning)
	if err != nil {
		t.Fatalf("CreateCleaningRequest: %v", err)
	}
	want := time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC)
	if !got.ScheduledDate.Equal(want) || !repo.date.Equal(want) {
		t.Fatalf("scheduled date = %s (repo %s), want %s", got.ScheduledDate, repo.date, want)
	}
}

func TestCreateCleaningRequestDemoAllowsSunday(t *testing.T) {
	repo := &recordingRepo{}
	svc := &CleaningService{
		repo: repo,
		loc:  time.UTC,
		now:  func() time.Time { return time.Date(2026, time.December, 6, 12, 0, 0, 0, time.UTC) },
		// 2026-12-06 is a Sunday. Demo mode lifts the common-only rule.
		demoBookForToday: true,
		demoAllowSunday:  true,
	}

	got, err := svc.CreateCleaningRequest(context.Background(), 1, nil, model.CleaningSlotMorning)
	if err != nil {
		t.Fatalf("CreateCleaningRequest: %v", err)
	}
	want := time.Date(2026, time.December, 6, 0, 0, 0, 0, time.UTC)
	if !got.ScheduledDate.Equal(want) || !repo.date.Equal(want) {
		t.Fatalf("scheduled date = %s (repo %s), want %s", got.ScheduledDate, repo.date, want)
	}
}
