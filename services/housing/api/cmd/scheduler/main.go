// Command scheduler computes and optionally writes the cleaning plan for one
// day, and closes shifts whose date has passed.
//
// Modes:
//   - dry-run (default): read the database, compute the plan, print it;
//   - --write: compute and persist the plan (needs --supervisor);
//   - --close: cancel stale shifts through today and exit;
//   - --daemon: every day at 07:00 persist the plan for that day, and every day
//     at 19:55 close the shifts whose date is today or past.
//
// The daemon is the in-process equivalent of a cron entry. It plans for the
// day it wakes up on (requests for D are booked from D-1 20:00 to D 07:00, and
// the cleaning happens on D from 08:00). The 19:55 close runs just before the
// next booking window opens at 20:00, so a shift left in planned with pending
// work never survives into the next request batch.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/repository"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "scheduler error: %v\n", err)
		os.Exit(1)
	}
}

const (
	// runAttempts bounds the retries of one daily run. Transient database or
	// lock errors must not lose the day's plan.
	runAttempts = 5
	// retryDelay is the first backoff between two attempts; it doubles on every
	// failed attempt and is capped at retryDelayMax.
	retryDelay    = 5 * time.Second
	retryDelayMax = time.Minute
	// catchUpWindow bounds the startup catch-up. A restart long after the
	// cutoff must not generate a plan for a day that is already over.
	catchUpWindow = 5 * time.Hour
	// closeHour and closeMinute are when stale shifts are cancelled. It runs
	// just before the booking window opens at 20:00, so the next request
	// batch never sees leftover planned shifts from the day that ended.
	closeHour   = 19
	closeMinute = 55
)

func run() error {
	campus := flag.String("campus", "rabat", "campus code")
	dateFlag := flag.String("date", "", "planning date (YYYY-MM-DD); dry-run defaults to tomorrow")
	nmax := flag.Int("nmax", 0, "operator-days to use; 0 = all operators assigned to the campus")
	supervisor := flag.Int64("supervisor", 0, "supervisor user id (required with --write/--daemon)")
	tz := flag.String("tz", "Africa/Casablanca", "IANA timezone used by the daemon and the default planning date")
	write := flag.Bool("write", false, "write the plan to the database")
	closeStale := flag.Bool("close", false, "cancel shifts through today and exit")
	daemon := flag.Bool("daemon", false, "run every day at 07:00 (plan) and 19:55 (close stale shifts)")
	verbose := flag.Bool("verbose", false, "print every shift with its ordered tasks (dry-run only)")
	planFile := flag.String("plan-file", "", "write the verbose plan (all shifts and tasks) to this file")
	flag.Parse()

	if (*write || *daemon) && *supervisor <= 0 {
		return fmt.Errorf("--write/--daemon requires --supervisor <id>")
	}
	if *closeStale && *daemon {
		return fmt.Errorf("--close and --daemon are mutually exclusive")
	}
	if *nmax < 0 {
		return fmt.Errorf("--nmax must be >= 0 (0 means all assigned operators)")
	}

	loc, err := time.LoadLocation(*tz)
	if err != nil {
		return fmt.Errorf("invalid --tz %q: %w", *tz, err)
	}

	if err := platformconfig.LoadDotenv(); err != nil {
		return fmt.Errorf("loading dotenv: %w", err)
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("pinging database: %w", err)
	}

	repo := repository.NewCleaningRepository(pool)

	if *closeStale {
		through := time.Now().In(loc)
		summary, err := closeWithRetry(ctx, repo, through)
		if err != nil {
			return err
		}
		fmt.Printf("Closed %d shifts, %d tasks, %d requests through %s\n",
			summary.Shifts, summary.Tasks, summary.Requests, through.Format("2006-01-02"))
		return nil
	}

	if *daemon {
		return daemonLoop(ctx, repo, *campus, *nmax, *supervisor, loc, *planFile)
	}

	date, err := resolveDate(*dateFlag, loc)
	if err != nil {
		return err
	}

	if *write {
		summary, err := runOnce(ctx, repo, *campus, date, *nmax, *supervisor, *planFile)
		if err != nil {
			return err
		}
		fmt.Printf("Plan written for %s: %d half-day shifts, %d tasks, %d scheduled, %d rejected\n",
			date.Format("2006-01-02"), summary.Shifts, summary.Tasks, summary.Scheduled, summary.Rejected)
		return nil
	}

	input, err := loadInput(ctx, repo, *campus, date, *nmax)
	if err != nil {
		return err
	}
	plan := scheduler.BuildPlan(input)
	printPlan(date, *campus, input, plan, *verbose)
	if *planFile != "" {
		if err := writePlanFile(*planFile, date, *campus, input, plan); err != nil {
			return fmt.Errorf("writing plan file %s: %w", *planFile, err)
		}
	}
	return nil
}

// runOnce loads the input, builds the plan and writes it. When planFile is
// set, the verbose plan (every shift and ordered task) is written to that file
// after a successful database write, so the file and the database agree.
func runOnce(
	ctx context.Context,
	repo *repository.CleaningRepository,
	campus string,
	date time.Time,
	nmax int,
	supervisorID int64,
	planFile string,
) (repository.WriteSummary, error) {
	input, err := loadInput(ctx, repo, campus, date, nmax)
	if err != nil {
		return repository.WriteSummary{}, err
	}
	plan := scheduler.BuildPlan(input)
	summary, err := repo.WritePlan(ctx, date, plan, supervisorID)
	if err != nil {
		return summary, err
	}
	if planFile != "" {
		if err := writePlanFile(planFile, date, campus, input, plan); err != nil {
			// The plan is already committed; a report file must not fail the
			// run. Log it so the operator can fix the path.
			log.Printf("scheduler: could not write plan file %s: %v", planFile, err)
		}
	}
	return summary, nil
}

func loadInput(
	ctx context.Context,
	repo *repository.CleaningRepository,
	campus string,
	date time.Time,
	nmax int,
) (scheduler.PlanInput, error) {
	campusID, err := repo.CampusIDByCode(ctx, campus)
	if err != nil {
		return scheduler.PlanInput{}, err
	}

	operatorDays := nmax
	if operatorDays == 0 {
		operatorDays, err = repo.CountAssignedOperators(ctx, campusID)
		if err != nil {
			return scheduler.PlanInput{}, err
		}
		if operatorDays == 0 {
			return scheduler.PlanInput{}, fmt.Errorf(
				"no housekeeper operator is assigned to campus %q; run seed-assignments first",
				campus,
			)
		}
	}

	input, err := repo.LoadPlanInput(ctx, campusID, date)
	if err != nil {
		return scheduler.PlanInput{}, err
	}
	input.NMax = operatorDays
	input.AllowSunday = platformconfig.GetenvBool("DEMO_ALLOW_SUNDAY", false)
	return input, nil
}

// nextCutoff returns the next 07:00 in loc strictly after now.
func nextCutoff(now time.Time, loc *time.Location) time.Time {
	cutoff := time.Date(now.Year(), now.Month(), now.Day(), 7, 0, 0, 0, loc)
	if !now.Before(cutoff) {
		cutoff = cutoff.Add(24 * time.Hour)
	}
	return cutoff
}

// catchUpCutoff returns today's 07:00 when the daemon starts within the
// catch-up window (07:00 to 12:00). Outside that window the day is already
// under way and a late plan would be misleading, so no catch-up is done.
func catchUpCutoff(now time.Time, loc *time.Location) (time.Time, bool) {
	cutoff := time.Date(now.Year(), now.Month(), now.Day(), 7, 0, 0, 0, loc)
	if now.Before(cutoff) || now.Sub(cutoff) >= catchUpWindow {
		return time.Time{}, false
	}
	return cutoff, true
}

// runWithRetry computes and writes the plan for date, retrying transient
// failures with exponential backoff. A failed 07:00 run must not lose the whole
// day: the daemon retries a few times before logging the final failure.
func runWithRetry(
	ctx context.Context,
	repo *repository.CleaningRepository,
	campus string,
	date time.Time,
	nmax int,
	supervisorID int64,
	planFile string,
) (repository.WriteSummary, error) {
	var lastErr error
	delay := retryDelay

	for attempt := 1; attempt <= runAttempts; attempt++ {
		summary, err := runOnce(ctx, repo, campus, date, nmax, supervisorID, planFile)
		if err == nil {
			return summary, nil
		}
		lastErr = err

		if attempt == runAttempts {
			break
		}
		log.Printf("scheduler: %s attempt %d/%d failed: %v (retrying in %s)",
			date.Format("2006-01-02"), attempt, runAttempts, err, delay)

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

// daemonLoop runs two daily jobs: the 07:00 plan and the 19:55 close of stale
// shifts. Errors are retried with backoff, then logged; the loop keeps going.
func daemonLoop(
	ctx context.Context,
	repo *repository.CleaningRepository,
	campus string,
	nmax int,
	supervisorID int64,
	loc *time.Location,
	planFile string,
) error {
	// A restart shortly after the cutoff must not skip today's plan. WritePlan
	// is idempotent, so a redundant attempt is harmless and logs a conflict.
	if cutoff, ok := catchUpCutoff(time.Now().In(loc), loc); ok {
		log.Printf("scheduler: catch-up run for %s", cutoff.Format("2006-01-02"))
		summary, err := runWithRetry(ctx, repo, campus, cutoff, nmax, supervisorID, planFile)
		if err != nil {
			log.Printf("scheduler: catch-up for %s failed: %v", cutoff.Format("2006-01-02"), err)
		} else {
			log.Printf("scheduler: catch-up %s → %d half-day shifts, %d tasks, %d scheduled, %d rejected",
				cutoff.Format("2006-01-02"), summary.Shifts, summary.Tasks, summary.Scheduled, summary.Rejected)
		}
	}

	// Close catch-up: through yesterday is always safe because today's shifts
	// may still be running. A restart after 19:55 also closes today.
	now := time.Now().In(loc)
	through := now.AddDate(0, 0, -1)
	if !now.Before(closeDate(now, loc)) {
		through = now
	}
	summary, err := closeWithRetry(ctx, repo, through)
	if err != nil {
		log.Printf("scheduler: close catch-up through %s failed after %d attempts: %v",
			through.Format("2006-01-02"), runAttempts, err)
	} else {
		logClose(through, summary, "catch-up")
	}

	for {
		now := time.Now().In(loc)
		planAt := nextCutoff(now, loc)
		staleAt := nextCloseCutoff(now, loc)

		if staleAt.Before(planAt) {
			log.Printf("scheduler: next close at %s", staleAt.Format(time.RFC3339))
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Until(staleAt)):
			}

			summary, err := closeWithRetry(ctx, repo, staleAt)
			if err != nil {
				log.Printf("scheduler: close through %s failed after %d attempts: %v",
					staleAt.Format("2006-01-02"), runAttempts, err)
				continue
			}
			logClose(staleAt, summary, "")
			continue
		}

		log.Printf("scheduler: next plan at %s", planAt.Format(time.RFC3339))
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Until(planAt)):
		}

		summary, err := runWithRetry(ctx, repo, campus, planAt, nmax, supervisorID, planFile)
		if err != nil {
			log.Printf("scheduler: run for %s failed after %d attempts: %v",
				planAt.Format("2006-01-02"), runAttempts, err)
			continue
		}
		log.Printf("scheduler: %s → %d half-day shifts, %d tasks, %d scheduled, %d rejected",
			planAt.Format("2006-01-02"), summary.Shifts, summary.Tasks, summary.Scheduled, summary.Rejected)
	}
}

// closeDate returns today's 19:55 in loc.
func closeDate(now time.Time, loc *time.Location) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), closeHour, closeMinute, 0, 0, loc)
}

// nextCloseCutoff returns the next 19:55 in loc strictly after now.
func nextCloseCutoff(now time.Time, loc *time.Location) time.Time {
	cutoff := closeDate(now, loc)
	if !now.Before(cutoff) {
		cutoff = cutoff.Add(24 * time.Hour)
	}
	return cutoff
}

func logClose(through time.Time, summary repository.CloseSummary, prefix string) {
	label := "scheduler"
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

// closeWithRetry cancels stale shifts, retrying transient failures with the
// same backoff as the plan run.
func closeWithRetry(
	ctx context.Context,
	repo *repository.CleaningRepository,
	through time.Time,
) (repository.CloseSummary, error) {
	var lastErr error
	delay := retryDelay

	for attempt := 1; attempt <= runAttempts; attempt++ {
		summary, err := repo.CloseStaleShifts(ctx, through)
		if err == nil {
			return summary, nil
		}
		lastErr = err

		if attempt == runAttempts {
			break
		}
		log.Printf("scheduler: close through %s attempt %d/%d failed: %v (retrying in %s)",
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

func resolveDate(value string, loc *time.Location) (time.Time, error) {
	if value == "" {
		now := time.Now().In(loc)
		y, m, d := now.Date()
		return time.Date(y, m, d+1, 0, 0, 0, 0, loc), nil
	}
	date, err := time.ParseInLocation("2006-01-02", value, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --date %q: %w", value, err)
	}
	return date, nil
}

func printPlan(date time.Time, campus string, input scheduler.PlanInput, plan scheduler.Plan, verbose bool) {
	printPlanTo(os.Stdout, date, campus, input, plan, verbose)
}

// printPlanTo writes the human-readable plan to w. The dry-run prints it to
// stdout; --plan-file writes the same verbose output to disk after a successful
// database write.
// formatRatio renders part/total as a one-decimal percentage, or n/a when the
// denominator is zero.
func formatRatio(part, total int) string {
	if total == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", float64(part)/float64(total)*100)
}

func printPlanTo(w io.Writer, date time.Time, campus string, input scheduler.PlanInput, plan scheduler.Plan, verbose bool) {
	commonPlaced := 0
	fillMinutes := 0
	travelMinutes := 0
	for _, s := range plan.Shifts {
		fillMinutes += s.Fill()
		travelMinutes += s.Travel()
		for _, t := range s.Tasks {
			if t.IsCommon() {
				commonPlaced++
			}
		}
	}

	commonMorning, commonAfternoon := 0, 0
	for _, s := range plan.Shifts {
		for _, t := range s.Tasks {
			if !t.IsCommon() {
				continue
			}
			switch s.Block {
			case scheduler.BlockMorning:
				commonMorning++
			case scheduler.BlockAfternoon:
				commonAfternoon++
			}
		}
	}

	requestMorning, requestAfternoon := 0, 0
	requestBlocks := make(map[int64]scheduler.Block, len(input.Requests))
	for _, req := range input.Requests {
		requestBlocks[req.RequestID] = req.Block
		switch req.Block {
		case scheduler.BlockMorning:
			requestMorning++
		case scheduler.BlockAfternoon:
			requestAfternoon++
		}
	}

	rejectedMorning, rejectedAfternoon := 0, 0
	for _, id := range plan.Rejected {
		switch requestBlocks[id] {
		case scheduler.BlockMorning:
			rejectedMorning++
		case scheduler.BlockAfternoon:
			rejectedAfternoon++
		}
	}

	commonTotal := 0
	for _, res := range input.Residences {
		for _, u := range res.Units {
			if u.Type.IsCommon() {
				commonTotal++
			}
		}
	}

	fmt.Fprintf(w, "Plan for %s (campus %s)\n", date.Format("2006-01-02"), campus)
	fmt.Fprintf(w, "  residences      : %d\n", len(input.Residences))
	fmt.Fprintf(w, "  requests        : %d\n", len(input.Requests))
	fmt.Fprintf(w, "  operator-days   : %d\n", input.NMax)
	fmt.Fprintf(w, "  shifts          : %d\n", len(plan.Shifts))
	fmt.Fprintf(w, "  accepted        : %d\n", len(plan.Accepted))
	fmt.Fprintf(w, "  rejected        : %d\n", len(plan.Rejected))
	if len(plan.Rejected) > 0 {
		byReason := make(map[string]int)
		for _, id := range plan.Rejected {
			reason := plan.RejectReasons[id]
			if reason == "" {
				reason = scheduler.RejectNoShift
			}
			byReason[reason]++
		}
		reasons := make([]string, 0, len(byReason))
		for reason := range byReason {
			reasons = append(reasons, reason)
		}
		sort.Strings(reasons)
		for _, reason := range reasons {
			fmt.Fprintf(w, "    %-12s: %d\n", reason, byReason[reason])
		}
	}
	if plan.NoCapacityBefore > 0 {
		capNote := ""
		if plan.Phase2CapReached {
			capNote = " (cap reached)"
		}
		fmt.Fprintf(w, "  phase2 moves    : %d%s\n", plan.Phase2Moves, capNote)
		fmt.Fprintf(w, "  no_capacity     : %d -> %d\n", plan.NoCapacityBefore, len(plan.NoCapacity))
	}
	fmt.Fprintf(w, "  common placed   : %d / %d\n", commonPlaced, commonTotal)
	fmt.Fprintf(w, "  slot demand     : morning %d/%d (%s) | afternoon %d/%d (%s)\n",
		requestMorning, len(input.Requests), formatRatio(requestMorning, len(input.Requests)),
		requestAfternoon, len(input.Requests), formatRatio(requestAfternoon, len(input.Requests)))
	fmt.Fprintf(w, "  common by block : morning %d/%d (%s) | afternoon %d/%d (%s)\n",
		commonMorning, commonPlaced, formatRatio(commonMorning, commonPlaced),
		commonAfternoon, commonPlaced, formatRatio(commonAfternoon, commonPlaced))
	fmt.Fprintf(w, "  rejected by slot: morning %d/%d (%s) | afternoon %d/%d (%s)\n",
		rejectedMorning, len(plan.Rejected), formatRatio(rejectedMorning, len(plan.Rejected)),
		rejectedAfternoon, len(plan.Rejected), formatRatio(rejectedAfternoon, len(plan.Rejected)))
	fmt.Fprintf(w, "  reject rate     : morning %d/%d (%s) | afternoon %d/%d (%s)\n",
		rejectedMorning, requestMorning, formatRatio(rejectedMorning, requestMorning),
		rejectedAfternoon, requestAfternoon, formatRatio(rejectedAfternoon, requestAfternoon))
	fmt.Fprintf(w, "  task minutes    : %d\n", fillMinutes)
	fmt.Fprintf(w, "  travel minutes  : %d\n", travelMinutes)
	if len(plan.OverBudget) > 0 {
		fmt.Fprintf(w, "  WARNING         : over operator budget for residences %v\n", plan.OverBudget)
	}

	pairs, singles := scheduler.PairShifts(plan.Shifts)

	shiftsMorning, shiftsAfternoon := 0, 0
	for _, s := range plan.Shifts {
		switch s.Block {
		case scheduler.BlockMorning:
			shiftsMorning++
		case scheduler.BlockAfternoon:
			shiftsAfternoon++
		}
	}

	singleMorning, singleAfternoon := 0, 0
	for _, s := range singles {
		switch s.Block {
		case scheduler.BlockMorning:
			singleMorning++
		case scheduler.BlockAfternoon:
			singleAfternoon++
		}
	}

	fmt.Fprintf(w, "  shifts by block : morning %d/%d (%s) | afternoon %d/%d (%s)\n",
		shiftsMorning, len(plan.Shifts), formatRatio(shiftsMorning, len(plan.Shifts)),
		shiftsAfternoon, len(plan.Shifts), formatRatio(shiftsAfternoon, len(plan.Shifts)))
	fmt.Fprintf(w, "  pairs           : %d\n", len(pairs))
	fmt.Fprintf(w, "  singles         : %d (morning %d / afternoon %d)\n",
		len(singles), singleMorning, singleAfternoon)
	fmt.Fprintf(w, "  operators       : %d (%d full-day + %d half-day)\n",
		len(pairs)+len(singles), len(pairs), len(singles))

	counts := make(map[int64][2]int)
	for _, s := range plan.Shifts {
		c := counts[s.Residence]
		if s.Block == scheduler.BlockMorning {
			c[0]++
		} else {
			c[1]++
		}
		counts[s.Residence] = c
	}
	ids := make([]int64, 0, len(counts))
	for id := range counts {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	fmt.Fprintln(w, "  shifts per residence (morning/afternoon):")
	for _, id := range ids {
		c := counts[id]
		fmt.Fprintf(w, "    residence %d: %d / %d\n", id, c[0], c[1])
	}

	if !verbose {
		return
	}
	printShiftsTo(w, plan.Shifts)
}

// printShiftsTo prints every half-day shift with its ordered task list, so a
// dry-run shows exactly what each operator does. Shifts are sorted by
// residence, block (morning first) and operator slot for a stable output.
func printShiftsTo(w io.Writer, shifts []*scheduler.Shift) {
	if len(shifts) == 0 {
		fmt.Fprintln(w, "  detailed shifts  : none")
		return
	}

	sorted := make([]*scheduler.Shift, len(shifts))
	copy(sorted, shifts)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Residence != b.Residence {
			return a.Residence < b.Residence
		}
		if a.Block != b.Block {
			return a.Block == scheduler.BlockMorning
		}
		return a.OperatorSlot < b.OperatorSlot
	})

	fmt.Fprintln(w, "  detailed shifts (task order within each half-day):")
	for _, s := range sorted {
		fmt.Fprintf(w, "    residence %d %-9s slot %-2d | fill %d/%d, travel %d | %d task(s)\n",
			s.Residence, s.Block, s.OperatorSlot,
			s.Fill(), scheduler.ShiftCapacity, s.Travel(), len(s.Tasks))
		for i, t := range s.Tasks {
			kind := "common"
			if !t.IsCommon() {
				kind = fmt.Sprintf("living req=%d", *t.RequestID)
			}
			fmt.Fprintf(w, "      %2d. %-14s %-8s %2d min  (%s)\n",
				i+1, t.UnitCode, t.UnitType, t.Duration, kind)
		}
	}
}

// writePlanFile writes the exact verbose plan that was just committed.
func writePlanFile(path string, date time.Time, campus string, input scheduler.PlanInput, plan scheduler.Plan) error {
	var b strings.Builder
	printPlanTo(&b, date, campus, input, plan, true)
	return os.WriteFile(path, []byte(b.String()), 0o644)
}
