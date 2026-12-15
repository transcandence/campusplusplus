// Package schedulerjob runs the daily cleaning planning inside the housing
// server process: at 07:00 it writes the day's plan (shifts unassigned),
// and five minutes before the booking window opens it closes stale shifts.
// There is no separate scheduler binary.
package schedulerjob

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/repository"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

const (
	runAttempts   = 5
	retryDelay    = 5 * time.Second
	retryDelayMax = time.Minute
	catchUpWindow = 5 * time.Hour
)

// Permanent plan failures: retrying within the same run cannot fix them
// (nobody becomes an operator or supervisor in the next minute), so the
// retry loop stops at the first attempt instead of burning ~75s on backoff.
var (
	errNoActiveOperators   = errors.New("no active housekeeper operators")
	errNoActiveSupervisors = errors.New("no active housekeeper supervisor")
)

// isPermanentPlanError reports whether retrying PlanCampus cannot succeed:
// the plan already exists, the plan is infeasible for the campus budget,
// the campus has no active operators/supervisors, or Identity is
// misconfigured (auth/token) rather than temporarily unavailable. Unknown
// errors stay transient and keep the retry behavior.
func isPermanentPlanError(err error) bool {
	return errors.Is(err, repository.ErrPlanAlreadyExists) ||
		errors.Is(err, repository.ErrPlanInfeasible) ||
		errors.Is(err, errNoActiveOperators) ||
		errors.Is(err, errNoActiveSupervisors) ||
		errors.Is(err, model.ErrDirectoryMisconfigured)
}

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
		through = closeThroughDate(now, r.closeMinutes)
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

		if !staleAt.After(planAt) {
			log.Printf("schedulerjob: next close at %s", staleAt.Format(time.RFC3339))
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Until(staleAt)):
			}
			through := closeThroughDate(staleAt, r.closeMinutes)
			if summary, err := r.closeWithRetry(ctx, through); err != nil {
				log.Printf("schedulerjob: close through %s failed after %d attempts: %v",
					through.Format("2006-01-02"), runAttempts, err)
			} else {
				logClose(through, summary, "")
			}
			if staleAt.Equal(planAt) {
				if ctx.Err() != nil {
					return nil
				}
				r.runAllCampuses(ctx, planAt)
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

// listCampusesWithRetry loads the campus list with the same backoff as the
// plan and close runs. Without it, one transient failure at 07:00 (or in the
// startup catch-up) would lose the whole day's planning for every campus.
func (r *Runner) listCampusesWithRetry(ctx context.Context) ([]repository.CampusRef, error) {
	var lastErr error
	delay := retryDelay
	for attempt := 1; attempt <= runAttempts; attempt++ {
		campuses, err := r.repo.ListCampuses(ctx)
		if err == nil {
			return campuses, nil
		}
		lastErr = err
		if attempt == runAttempts {
			break
		}
		log.Printf("schedulerjob: list campuses attempt %d/%d failed: %v (retrying in %s)",
			attempt, runAttempts, err, delay)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
		if delay > retryDelayMax {
			delay = retryDelayMax
		}
	}
	return nil, lastErr
}

// CampusPlanResult is the outcome of planning one campus for a date.
type CampusPlanResult struct {
	CampusID int64
	Code     string
	Summary  repository.WriteSummary
	Err      error
}

// PlanAllCampuses plans every campus for date, in campus-id order, and
// returns one result per campus. It is the same code path the daily loop
// uses; the dev trigger endpoint calls it directly. A per-campus error
// (including ErrPlanAlreadyExists) is reported in that campus's result,
// not returned — only listing the campuses can fail the whole call.
func (r *Runner) PlanAllCampuses(ctx context.Context, date time.Time) ([]CampusPlanResult, error) {
	return r.PlanAllCampusesWithBudget(ctx, date, 0)
}

// PlanAllCampusesWithBudget is PlanAllCampuses with an operator-budget
// override: nmaxOverride > 0 replaces the Identity operator count as the
// plan budget for every campus. Dev-endpoint only — it exists so a local
// stack with a handful of real operator accounts can still plan the full
// inventory; the daily loop always passes 0 (real Identity count).
func (r *Runner) PlanAllCampusesWithBudget(ctx context.Context, date time.Time, nmaxOverride int) ([]CampusPlanResult, error) {
	campuses, err := r.listCampusesWithRetry(ctx)
	if err != nil {
		return nil, err
	}
	results := make([]CampusPlanResult, 0, len(campuses))
	for _, c := range campuses {
		summary, err := r.planCampusWithRetry(ctx, c.ID, date, nmaxOverride)
		results = append(results, CampusPlanResult{
			CampusID: c.ID,
			Code:     c.Code,
			Summary:  summary,
			Err:      err,
		})
	}
	return results, nil
}

func (r *Runner) runAllCampuses(ctx context.Context, date time.Time) {
	results, err := r.PlanAllCampuses(ctx, date)
	if err != nil {
		log.Printf("schedulerjob: list campuses for %s failed after %d attempts: %v",
			date.Format("2006-01-02"), runAttempts, err)
		return
	}
	for _, res := range results {
		if res.Err != nil {
			if errors.Is(res.Err, repository.ErrPlanAlreadyExists) {
				log.Printf("schedulerjob: campus %s (%d) plan for %s already exists, skipping",
					res.Code, res.CampusID, date.Format("2006-01-02"))
			} else {
				log.Printf("schedulerjob: campus %s (%d) plan for %s failed after %d attempts: %v",
					res.Code, res.CampusID, date.Format("2006-01-02"), runAttempts, res.Err)
			}
			continue
		}
		log.Printf("schedulerjob: campus %s %s → %d half-day shifts, %d tasks, %d scheduled, %d rejected",
			res.Code, date.Format("2006-01-02"), res.Summary.Shifts, res.Summary.Tasks, res.Summary.Scheduled, res.Summary.Rejected)
	}
}

// PlanCampus builds and writes one campus's plan for date. Shifts are
// created unassigned; the supervisor stamp is the lowest-ID active
// supervisor Identity returned for the campus.
func (r *Runner) PlanCampus(ctx context.Context, campusID int64, date time.Time) (repository.WriteSummary, error) {
	return r.planCampus(ctx, campusID, date, 0)
}

// planCampus is PlanCampus with an optional budget override: when
// nmaxOverride > 0 it replaces the Identity operator count (dev endpoint
// only, see PlanAllCampusesWithBudget).
func (r *Runner) planCampus(ctx context.Context, campusID int64, date time.Time, nmaxOverride int) (repository.WriteSummary, error) {
	count := nmaxOverride
	if count <= 0 {
		var err error
		count, err = r.identity.CountHousekeeperOperators(ctx, campusID)
		if err != nil {
			return repository.WriteSummary{}, fmt.Errorf("count housekeeper operators: %w", err)
		}
		if count <= 0 {
			return repository.WriteSummary{}, fmt.Errorf("%w on campus %d", errNoActiveOperators, campusID)
		}
	}
	supervisors, err := r.identity.ListHousekeeperSupervisors(ctx, campusID)
	if err != nil {
		return repository.WriteSummary{}, fmt.Errorf("list housekeeper supervisors: %w", err)
	}
	if len(supervisors) == 0 {
		return repository.WriteSummary{}, fmt.Errorf("%w on campus %d", errNoActiveSupervisors, campusID)
	}

	input, err := r.repo.LoadPlanInput(ctx, campusID, date)
	if err != nil {
		return repository.WriteSummary{}, err
	}
	input.NMax = count
	plan := scheduler.BuildPlan(input)
	return r.repo.WritePlan(ctx, date, plan, supervisors[0])
}

func (r *Runner) planCampusWithRetry(ctx context.Context, campusID int64, date time.Time, nmaxOverride int) (repository.WriteSummary, error) {
	var lastErr error
	delay := retryDelay
	for attempt := 1; attempt <= runAttempts; attempt++ {
		summary, err := r.planCampus(ctx, campusID, date, nmaxOverride)
		if err == nil {
			return summary, nil
		}
		lastErr = err
		if isPermanentPlanError(err) {
			log.Printf("schedulerjob: campus %d %s permanent failure, not retrying: %v",
				campusID, date.Format("2006-01-02"), err)
			break
		}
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

func closeThroughDate(at time.Time, closeMinutes int) time.Time {
	day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
	if closeMinutes > 17*60 {
		return day
	}
	return day.AddDate(0, 0, -1)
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
