# campusplusplus

> ft_transcendence — a campus & housing management platform built as
> microservices (housing, identity, …).

## Cleaning flow at a glance

```text
20:00–23:59 (campus time)   student books a cleaning for tomorrow
        │                   status = pending
        ▼
07:00 cutoff                scheduler builds and writes the plan
        │
        ├── accepted  → status = scheduled, shift + tasks created
        └── rejected  → status = rejected + rejection reason
```

- Booking is only open **20:00–23:59**; outside that window the API returns
  `422 outside_booking_window`.
- Requests stay `pending` until the cutoff. There is **no live acceptance** and
  no student cancellation.
- The 7-day rule is rolling from `dorm_units.last_cleaned_at`.
- Sunday is **common-only** (no living-unit requests).
- Rejection reasons: `no_capacity`, `no_shift`, `stay_ended`, `expired`.

Scheduler commands:

```bash
make scheduler mode=dry
make scheduler mode=write SUPERVISOR_ID=<identity-user-id>
make scheduler mode=daemon SUPERVISOR_ID=<identity-user-id>
make seed service=assignments
```

Demo mode (one-hour defence; the algorithm is unchanged, only the calendar is
compressed):

```bash
make demo-up                 # book for today + allow Sunday (demo-only)
make demo-student            # prepare the clickable student flow
make demo-schedule           # write today's plan from pending requests
make demo N=1000             # seed 1000 requests, accept/reject + auto-assign
                             # also writes the verbose plan to plan.txt
make demo N=500 DISTRIBUTION=concentrated  # R1-R4, to show no_capacity
make demo N=500 SLOT_RATIO=70/30           # skewed morning/afternoon demand
make demo-reset              # remove demo rows and today's plan
make test-7day               # prove the rolling 7-day rule
```

See `docs/demo-mode.md` for the demo-mode rationale and `demo.md` for the
complete step-by-step test procedure.

See `docs/housing-cleaning-request.md` for the full API/lifecycle and
`docs/algo2_vs_doc.md` for the gaps versus the original specification.

End-to-end HTTP test (requires the stack to be running):

```bash
make e2e-housing
```

See `tools/e2e/README.md` for prerequisites and options.

Algorithm stress suite:

```bash
cd services/housing/api
go test ./internal/scheduler -v
SCHEDULER_WEEK_SEEDS=30 go test ./internal/scheduler \
  -run TestComprehensiveRandomizedWeeks -v
go test -race ./internal/scheduler
```

Every command (unit, DB integration, e2e, dry-run, Python reference) is
documented in `test-algo.md`.

## Modules of Choice

### Major (2 points) — Cleaning Scheduling & Optimization Engine

#### Why we chose this module

The housing service already models cleaning requests, housekeeper assignments,
cleaning shifts and tasks. But nothing turned a pool of requests into an actual
daily plan: the scheduler was the missing piece. This module closes the loop —
it is the algorithm that decides, every day, which requests are accepted,
which operator cleans what, in which order, and with how much walking time.

Without it, the cleaning domain of the housing service is a dead end:
requests pile up and no one is ever assigned anything.

#### What technical challenges it addresses

- **An NP-hard problem.** Packing tasks into 240-minute shifts (bin packing)
  while minimizing walking between them (VRP / TSP). We solve it with a
  travel-aware insertion heuristic plus local search, and we *measure* how far
  we are from the ideal instead of pretending it is solved exactly.

- **A physical travel model.** Walking is not free: `fill + travel ≤ 240`.
  A plan is executable, not just "it fits on paper". Distances are modelled per
  building and per floor (capped), so an operator never overruns a half-day.

- **Mandatory common areas.** Corridors, kitchens and laundries are cleaned
  *every day, whatever the demand*, and are never rejected: capacity is reserved
  for them before answering students, and a plan that cannot place them is
  refused instead of silently dropping them.

- **Hard business rules.**
  - the **7-day rule** (a unit is cleaned at most once every 7 days, rolling);
  - **morning/afternoon pairing** and a **valid-day threshold** (≥ 210 min)
    so operators get full days, not half-days — under-filled shifts are merged
    and their marginal requests rejected (`no_shift`).

- **Fairness across residences and across days.** Operators are allocated by an
  α share proportional to each residence's *backlog* (units not cleaned in
  7+ days), so a residence served today yields operators tomorrow. No residence
  is systematically left behind.

- **Deterministic and provably correct.** Every invariant (no common rejected,
  no shift over 240, no task in two shifts, determinism, `max(morning,
  afternoon) ≤ N`) is checked by the Go suite
  (`internal/scheduler/comprehensive_test.go`) and by `tools/algo2_test.py`.

#### How it adds value to the project

- It automates the daily cleaning plan for **20 residences, ~5 740 units and
  113 operators** — work that is impossible to do manually every day.
- It makes the housing service functional end-to-end:
  request → plan → shift → task → completion.
- It is honest about its own quality. The Go implementation, on 30 randomized
  6-day weeks of the real campus layout, accepts **93.8–94.2 %** of the due
  living requests with **99.9–100 %** valid shifts. The Python reference
  (`tools/algo2_test.py`, different demand generator) reports **92 %** and
  decomposes the gap into −2.3 pts of structure and −5.7 pts of travel (the
  physical cost of walking, measured by disabling travel).

#### Why it deserves Major module status

- **Substantial, not trivial.** A multi-constraint optimization pipeline
  (allocation → travel-aware packing → consolidation → pairing), specified in
  `docs/cleaning__algorithm.md` and tracked in `docs/algo2_vs_doc.md`.
- **Technical complexity, demonstrated.** An NP-hard problem solved with
  heuristics whose optimality gap is measured, not assumed; mandatory-constraint
  guarantees; a fairness mechanism across days.
- **Relevant.** It is the core of the housing service, not a bolt-on feature.
- **Reproducible.** `python3 tools/algo2_test.py` re-runs the correctness
  invariants and the cost decomposition. The Go implementation has its own
  stress suite (invariants, randomized weeks, scale):
  `cd services/housing/api && go test ./internal/scheduler -v` and
  `SCHEDULER_WEEK_SEEDS=30 go test ./internal/scheduler -run TestComprehensiveRandomizedWeeks -v`.

