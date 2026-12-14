// Package schedulerjob runs the daily cleaning planning inside the housing
// server process: at 07:00 it writes the day's plan (shifts unassigned),
// and five minutes before the booking window opens it closes stale shifts.
// There is no separate scheduler binary.
package schedulerjob

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/repository"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

const (
	runAttempts   = 5
	retryDelay    = 5 * time.Second
	retryDelayMax = time.Minute
	catchUpWindow = 5 * time.Hour
)

type Identity interface {
	CountHousekeeperOperators(ctx context.Context, campusID int64) (int, error)
	ListHousekeeperSupervisors(ctx context.Context, campusID int64) ([]int64, error)
}

type Runner struct {
	repo         *repository.CleaningRepository
	identity     Identity
	loc          *time.Location
	closeMinutes int
}

func New(repo *repository.CleaningRepository, identity Identity, loc *time.Location, bookingStartMinutes int) *Runner {
	if loc == nil {
		loc = time.UTC
	}
	closeMinutes := (bookingStartMinutes - 5 + 1440) % 1440
	return &Runner{repo: repo, identity: identity, loc: loc, closeMinutes: closeMinutes}
}

// Run is the daily loop. It returns when ctx is cancelled (server shutdown).
func (r *Runner) Run(ctx context.Context) error {
	if cutoff, ok := catchUpCutoff(time.Now().In(r.loc), r.loc); ok {
		log.Printf("schedulerjob: catch-up run for %s", cutoff.Format("2006-01-02"))
		r.runAllCampuses(ctx, cutoff)
	}

	now := time.Now().In(r.loc)
	through := now.AddDate(0, 0, -1)
	if !now.Before(closeDate(now, r.loc, r.closeMinutes)) {
		through = now
	}
	if summary, err := r.closeWithRetry(ctx, through); err != nil {
		log.Printf("schedulerjob: close catch-up through %s failed after %d attempts: %v",
			through.Format("2006-01-02"), runAttempts, err)
	} else {
		logClose(through, summary, "catch-up")
	}

	for {
		now := time.Now().In(r.loc)
		planAt := nextCutoff(now, r.loc)
		staleAt := nextCloseCutoff(now, r.loc, r.closeMinutes)

		if staleAt.Before(planAt) {
			log.Printf("schedulerjob: next close at %s", staleAt.Format(time.RFC3339))
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Until(staleAt)):
			}
			if summary, err := r.closeWithRetry(ctx, staleAt); err != nil {
				log.Printf("schedulerjob: close through %s failed after %d attempts: %v",
					staleAt.Format("2006-01-02"), runAttempts, err)
			} else {
				logClose(staleAt, summary, "")
			}
			continue
		}

		log.Printf("schedulerjob: next plan at %s", planAt.Format(time.RFC3339))
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Until(planAt)):
		}
		r.runAllCampuses(ctx, planAt)
	}
}

func (r *Runner) runAllCampuses(ctx context.Context, date time.Time) {
	campuses, err := r.repo.ListCampuses(ctx)
	if err != nil {
		log.Printf("schedulerjob: list campuses for %s failed: %v", date.Format("2006-01-02"), err)
		return
	}
	for _, c := range campuses {
		summary, err := r.planCampusWithRetry(ctx, c.ID, date)
		if err != nil {
			log.Printf("schedulerjob: campus %s (%d) plan for %s failed after %d attempts: %v",
				c.Code, c.ID, date.Format("2006-01-02"), runAttempts, err)
			continue
		}
		log.Printf("schedulerjob: campus %s %s → %d half-day shifts, %d tasks, %d scheduled, %d rejected",
			c.Code, date.Format("2006-01-02"), summary.Shifts, summary.Tasks, summary.Scheduled, summary.Rejected)
	}
}

// PlanCampus builds and writes one campus's plan for date. Shifts are
// created unassigned; the supervisor stamp is the lowest-ID active
// supervisor Identity returned for the campus.
func (r *Runner) PlanCampus(ctx context.Context, campusID int64, date time.Time) (repository.WriteSummary, error) {
	count, err := r.identity.CountHousekeeperOperators(ctx, campusID)
	if err != nil {
		return repository.WriteSummary{}, fmt.Errorf("count housekeeper operators: %w", err)
	}
	if count <= 0 {
		return repository.WriteSummary{}, fmt.Errorf("no active housekeeper operators on campus %d", campusID)
	}
	supervisors, err := r.identity.ListHousekeeperSupervisors(ctx, campusID)
	if err != nil {
		return repository.WriteSummary{}, fmt.Errorf("list housekeeper supervisors: %w", err)
	}
	if len(supervisors) == 0 {
		return repository.WriteSummary{}, fmt.Errorf("no active housekeeper supervisor on campus %d", campusID)
	}

	input, err := r.repo.LoadPlanInput(ctx, campusID, date)
	if err != nil {
		return repository.WriteSummary{}, err
	}
	input.NMax = count
	plan := scheduler.BuildPlan(input)
	return r.repo.WritePlan(ctx, date, plan, supervisors[0])
}

func (r *Runner) planCampusWithRetry(ctx context.Context, campusID int64, date time.Time) (repository.WriteSummary, error) {
	var lastErr error
	delay := retryDelay
	for attempt := 1; attempt <= runAttempts; attempt++ {
		summary, err := r.PlanCampus(ctx, campusID, date)
		if err == nil {
			return summary, nil
		}
		lastErr = err
		if attempt == runAttempts {
			break
		}
		log.Printf("schedulerjob: campus %d %s attempt %d/%d failed: %v (retrying in %s)",
			campusID, date.Format("2006-01-02"), attempt, runAttempts, err, delay)
		select {
		case <-ctx.Done():
			return repository.WriteSummary{}, ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
		if delay > retryDelayMax {
			delay = retryDelayMax
		}
	}
	return repository.WriteSummary{}, lastErr
}

func (r *Runner) closeWithRetry(ctx context.Context, through time.Time) (repository.CloseSummary, error) {
	var lastErr error
	delay := retryDelay
	for attempt := 1; attempt <= runAttempts; attempt++ {
		summary, err := r.repo.CloseStaleShifts(ctx, through)
		if err == nil {
			return summary, nil
		}
		lastErr = err
		if attempt == runAttempts {
			break
		}
		log.Printf("schedulerjob: close through %s attempt %d/%d failed: %v (retrying in %s)",
			through.Format("2006-01-02"), attempt, runAttempts, err, delay)
		select {
		case <-ctx.Done():
			return repository.CloseSummary{}, ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
		if delay > retryDelayMax {
			delay = retryDelayMax
		}
	}
	return repository.CloseSummary{}, lastErr
}

func nextCutoff(now time.Time, loc *time.Location) time.Time {
	cutoff := time.Date(now.Year(), now.Month(), now.Day(), 7, 0, 0, 0, loc)
	if !now.Before(cutoff) {
		cutoff = cutoff.Add(24 * time.Hour)
	}
	return cutoff
}

func catchUpCutoff(now time.Time, loc *time.Location) (time.Time, bool) {
	cutoff := time.Date(now.Year(), now.Month(), now.Day(), 7, 0, 0, 0, loc)
	if now.Before(cutoff) || now.Sub(cutoff) >= catchUpWindow {
		return time.Time{}, false
	}
	return cutoff, true
}

func closeDate(now time.Time, loc *time.Location, closeMinutes int) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), closeMinutes/60, closeMinutes%60, 0, 0, loc)
}

func nextCloseCutoff(now time.Time, loc *time.Location, closeMinutes int) time.Time {
	cutoff := closeDate(now, loc, closeMinutes)
	if !now.Before(cutoff) {
		cutoff = cutoff.Add(24 * time.Hour)
	}
	return cutoff
}

func logClose(through time.Time, summary repository.CloseSummary, prefix string) {
	label := "schedulerjob"
	if prefix != "" {
		label += ": " + prefix
	}
	if summary.Shifts == 0 && summary.Tasks == 0 && summary.Requests == 0 {
		log.Printf("%s: nothing to close through %s", label, through.Format("2006-01-02"))
		return
	}
	log.Printf("%s: closed %d shifts, %d tasks, %d requests through %s",
		label, summary.Shifts, summary.Tasks, summary.Requests, through.Format("2006-01-02"))
}
