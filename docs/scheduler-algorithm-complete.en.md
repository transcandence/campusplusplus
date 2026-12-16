# Cleaning scheduling algorithm — complete reference

> **Code read on 2026-12-16.**
> This document is self-contained: it does not depend on any other existing
> `.md` file. It describes the behavior actually implemented in
> `services/housing/api`, from the data model through persistence and
> triggering.

## Table of contents

0. Executive summary
1. Data model
2. Full lifecycle
3. `BuildPlan` — overview
4. Step 1 — `newPlanContext`
5. Step 2 — initial alpha allocation
6. Step 3 — morning / afternoon local search
7. Step 4 — packing one residence
8. Step 5 — valid day and consolidation
9. Step 6 — global balancing
10. Step 7 — assembling the plan
11. Step 8 — targeted reallocation phase 2
12. Pairing
13. Persistence — `WritePlan`
14. Triggering — `scheduler-job`
21. Key function map
22. Glossary

---

## 0. Executive summary

The planning module is a **batch**: it receives the state of a campus for a
date, computes a cleaning plan for the day, then writes it to the database.

- **A shift = one operator's half-day**:
  - morning `08:00–12:00` = 240 minutes;
  - afternoon `13:00–17:00` = 240 minutes.
- **An operator can do at most one morning shift and one afternoon shift.**
  So `N` operators yield at most `N` morning shifts and `N` afternoon shifts,
  i.e. `2N` half-days and `N × 480` minutes.
- **Common areas are mandatory**: corridor, kitchen, laundry. They are never
  rejected. If they do not fit, the plan is marked `OverBudget` and `WritePlan`
  refuses to write it, returning `ErrPlanInfeasible`.
- **Student requests are optional**: they can be accepted (`scheduled`) or
  rejected (`no_capacity`, `no_shift`, `expired`, `stay_ended`).
- **The computation is pure**: `BuildPlan` touches neither the database, nor
  HTTP, nor time. It takes a `PlanInput` and returns a `Plan`.
- **Persistence is separate**: `WritePlan` translates the `Plan` into
  `cleaning_shifts` and `cleaning_tasks` rows and updates `cleaning_requests`.
  Shifts are written **unassigned** (`operator_id = NULL`); operator assignment
  is done later by a supervisor.
- **Triggering is embedded**: there is no more `cmd/scheduler` binary. The job
  runs inside the housing server process (`internal/scheduler-job`), enabled by
  `SCHEDULER_ENABLED=true`, and there is a dev HTTP endpoint
  (`POST /housing/dev/run-scheduler`, `ENV=dev` only).

Core files:

| File | Role |
|---|---|
| `internal/scheduler/model.go` | input/output types, durations, blocks, rejection reasons |
| `internal/scheduler/allocate.go` | alpha distribution + largest remainders |
| `internal/scheduler/plan.go` | `BuildPlan`, context, local search, assembly |
| `internal/scheduler/pack.go` | filling one residence's shifts |
| `internal/scheduler/valid.go` | merging underfilled shifts, filling, local balancing |
| `internal/scheduler/balance.go` | global morning/afternoon balancing |
| `internal/scheduler/pair.go` | morning + afternoon pairing (insertion order) |
| `internal/scheduler/surplus.go` | targeted reallocation phase 2 |
| `internal/scheduler/travel.go` | travel model and task sorting |
| `internal/scheduler-job/scheduler_job.go` | daily loop, retries, catch-up, closing |
| `internal/handler/dev_scheduler.go` | dev HTTP endpoint to run the plan |
| `internal/repository/scheduler.go` | reading units, requests and campuses |
| `internal/repository/scheduler_write.go` | transactional plan write |
| `internal/repository/cleaning.go` | request/task/shift lifecycle, 7 days |
| `internal/service/cleaning.go` | booking window, Sunday, date offset |
| `internal/client/identity.go` | active operator count and supervisor list |

---

## 1. Data model

### 1.1 Spatial hierarchy

```text
Campus
  └── Residence            (numeric code, e.g. "12")
        └── Building       (letter code, e.g. "A")
              └── Floor     (number, e.g. 2)
                    └── DormUnit
```

A `dorm_unit` is either:

- **living**: `room` or `apart`;
- **common**: `corridor`, `kitchen` or `laundry`.

The `dorm_units` table carries `last_cleaned_at`, stamped when a cleaning task is
**completed**. This column drives:

- the **7-day** rule when creating a request;
- the **`due`** flag used by the alpha allocation.

A unit is `due` when:

```sql
last_cleaned_at IS NULL
OR last_cleaned_at <= now() - interval '7 days'
```

### 1.2 Durations used by the algorithm

Durations are Go constants, not SQL columns:

| Type | Duration |
|---:|---|
| `room` | 30 min |
| `apart` | 60 min |
| `corridor` | 15 min |
| `kitchen` | 45 min |
| `laundry` | 50 min |

`DurationFor` in `model.go` is the single source of truth for these values.

### 1.3 Entities and statuses

#### Cleaning request — `cleaning_requests`

Statuses:

```text
pending → scheduled → completed
pending → rejected
scheduled → cancelled
pending → cancelled
```

Fields useful to the scheduler:

- `dorm_unit_id`;
- `student_id`, `stay_id`;
- `scheduled_date`, `slot` (`morning` / `afternoon`);
- `status`;
- `rejection_reason`, `rejected_at`, `rejected_by`;
- `year`, `iso_week` (legacy of the old quota, still filled in but the quota is
  no longer carried by these columns).

Important constraints:

- `uq_unit_one_live_request`: a unit can have **only one live request**
  (`pending` or `scheduled`) at a time.
- The 7-day rule is checked in the repository at creation time
  (`last_cleaned_at > now() - interval '7 days'` → refusal).

#### Shift — `cleaning_shifts`

A shift is a **half-day**:

- `block` ∈ `morning` / `afternoon`;
- `start_time` / `end_time` enforced by a CHECK:
  - morning: `08:00–12:00`;
  - afternoon: `13:00–17:00`;
- `residence_id` mandatory;
- `operator_id` nullable (a shift can be unassigned);
- `status` ∈ `planned` / `in_progress` / `completed` / `cancelled`;
- unique index `(operator_id, shift_date, block)`: an operator cannot have two
  shifts in the same block on the same day.

#### Task — `cleaning_tasks`

- `shift_id`, `dorm_unit_id`;
- `cleaning_request_id`: `NULL` for a common area, non-null for a student
  request;
- `block`: copy of the shift's block;
- `task_order`: execution order within the shift;
- `planned_start_time`, `planned_end_time`;
- `travel_seconds`: travel **before** the task;
- `status` ∈ `pending` / `in_progress` / `done` / `skipped`;
- `started_at`, `completed_at`, `actual_duration_seconds`.

### 1.4 What the scheduler receives exactly

`PlanInput` (in `model.go`):

```go
type PlanInput struct {
    Date       time.Time
    Residences []ResidenceInput
    Requests   []RequestInput
    NMax       int
}
```

With:

```go
type ResidenceInput struct {
    ID    int64
    Units []UnitInput
}

type UnitInput struct {
    ID       int64
    Code     string
    Building string
    Floor    int
    Type     UnitType
    Due      bool
}

type RequestInput struct {
    RequestID    int64
    UnitID       int64
    Block        Block
    RejectReason string
}
```

`NMax` is the number of available operator-days. It is **not** computed by the
repository: `LoadPlanInput` leaves it at zero and the caller (`scheduler-job`)
fills it in before calling `BuildPlan`. Two sources:

- the count of the campus's **active operators**, reported by Identity
  (`Identity.CountHousekeeperOperators` → `CountActiveHousekeeperOperators`):
  `role = 'worker'`, `worker_role = 'housekeeper_operator'`,
  `status = 'active'`, `deleted_at IS NULL`, `campus_id`;
- a forced value via the dev endpoint (`?nmax=`), used only locally to plan the
  full inventory with few real operators.

There is no more `--nmax` flag and no more `CountAssignedOperators`.

### 1.5 Reading data — `LoadPlanInput`

`LoadPlanInput(campusID, date)` makes two reads (units and requests). Besides
that, `ListCampuses` returns `(id, code)` of all campuses, ordered by id; this
is what lets the job plan **all campuses** of a run, not just one. `NMax` is
**not** read by the repository (see §1.4).

**1. The campus's units**

```sql
SELECT du.id, du.code, du.unit_type::text, b.code,
       fl.floor_number, b.residence_id,
       (du.last_cleaned_at IS NULL
        OR du.last_cleaned_at <= now() - interval '7 days') AS due
FROM dorm_units du
JOIN floors fl    ON fl.id = du.floor_id
JOIN buildings b  ON b.id = fl.building_id
JOIN residences r ON r.id = b.residence_id
WHERE r.campus_id = $1
ORDER BY b.residence_id, b.code, fl.floor_number, du.unit_number
```

Each `UnitInput.Due` is therefore computed by PostgreSQL, not by Go.

**2. Pending requests**

```sql
SELECT cr.id, cr.dorm_unit_id, cr.slot::text, cr.scheduled_date,
       s.status::text, s.end_date,
       (cr.scheduled_date < $1::date) AS expired,
       (s.status <> 'active' OR s.end_date < $1::date) AS stay_ended
FROM cleaning_requests cr
JOIN stays s        ON s.id = cr.stay_id
JOIN dorm_units du  ON du.id = cr.dorm_unit_id
JOIN floors fl      ON fl.id = du.floor_id
JOIN buildings b    ON b.id = fl.building_id
JOIN residences r   ON r.id = b.residence_id
WHERE cr.status = 'pending'
  AND cr.scheduled_date <= $1::date
  AND r.campus_id = $2
ORDER BY cr.id
```

Consequences:

- all `pending` requests whose date is **less than or equal to** the planned date
  are loaded (so also the backlog of previous days);
- `expired`: the request is dated before the planned day;
- `stay_ended`: the stay is no longer `active`, or its `end_date` is before the
  planned date;
- a request with a `RejectReason` is kept in the plan so it gets rejected, but it
  is not offered to packing.

---

## 2. Full lifecycle

### 2.1 Normal timeline

```text
D-1  20:00–23:59   the student creates a request for D
D    07:00         the scheduler-job computes and writes D's plan
D    08:00–12:00   morning shifts
D    13:00–17:00   afternoon shifts
D    19:55         close D's still-open shifts (bookingStart − 5 min)
D+7               the unit becomes `due` again
```

### 2.2 Creating a request

`CleaningService.CreateCleaningRequest`:

1. checks that the slot is `morning` or `afternoon`;
2. resolves the target date;
3. checks Sunday;
4. computes `isoYear`, `isoWeek`;
5. calls `CreateFromActiveStay`.

#### Date resolution

The booking window and the date offset are **configurable** (see `config.Load`):

- `BOOKING_WINDOW_START` / `BOOKING_WINDOW_END`: default `20:00` / `23:59`
  (inclusive), campus local time (`TIMEZONE`, default `Africa/Casablanca`).
- `BOOKING_DATE_OFFSET_DAYS`: default `1` (= tomorrow). `0` = same-day booking
  (demo), refused if `ENV=prod`.

`resolveScheduledDate`:

1. computes `now` in local time;
2. if `nowMinutes < start` or `nowMinutes > end`: `ErrOutsideBookingWindow`;
3. the target is `today + offset` (so **tomorrow** by default);
4. if the client provides an explicit date, it must be exactly the target,
   otherwise `ErrNotTomorrow`.

There is no more demo mode via `DEMO_*` flags nor `WithDemoRules`: only the
window/offset pair configures the calendar.

Then, if the target date is a Sunday: `ErrSundayNoLiving`. This rule is
**always** applied in the service, with no demo exception (and the algorithm does
the same, see §4.2).

#### Repository — `CreateFromActiveStay`

1. Looks up the student's `active` stay (one per student, guaranteed by
   `uq_student_active_stay`).
2. If `last_cleaned_at > now() - interval '7 days'`:
   `ErrUnitCleanedRecently`.
3. Inserts a `pending` request.
4. The `uq_unit_one_live_request` index prevents a second live request on the
   same unit.

### 2.3 Cutoff and plan

The scheduler-job wakes at **07:00** local time and, for **each campus**:

1. resolves the budget: `Identity.CountHousekeeperOperators(campusID)`;
2. resolves the supervisor: `Identity.ListHousekeeperSupervisors(campusID)`
   (first active id);
3. loads the campus state for the current day (`LoadPlanInput`);
4. `BuildPlan`;
5. `WritePlan`;
6. accepted requests become `scheduled`, the others `rejected` (done by
   `WritePlan`, see §13).

### 2.4 Execution

An operator sees their tasks via the API:

| Method | Route | Role |
|---|---|---|
| `GET` | `/housing/cleaning-tasks` | list the operator's tasks |
| `POST` | `/housing/cleaning-tasks/{taskId}/start` | `pending → in_progress` |
| `POST` | `/housing/cleaning-tasks/{taskId}/complete` | `in_progress → done` |
| `POST` | `/housing/cleaning-tasks/{taskId}/skip` | `pending|in_progress → skipped` |

Transitions:

- **Start**: `pending` task, owner = shift's operator. Writes `started_at`,
  recomputes the shift status.
- **Complete**: `in_progress` task. In a transaction:
  - task `done`, `completed_at`, `actual_duration_seconds`;
  - linked request → `completed`;
  - `dorm_units.last_cleaned_at = now()`;
  - shift status recomputed.
- **Skip**: `pending` or `in_progress` task → `skipped`. If the task came from a
  request:
  - request → `cancelled`;
  - the unit is **not** stamped as cleaned;
  - so it becomes bookable again.
- **Close stale**: `planned`/`in_progress` shifts dated `<= through` have their
  unfinished tasks set to `skipped`, their requests `cancelled`, then the shift
  becomes `cancelled`. Already-`completed` shifts are untouched.

#### Recomputing a shift's status

`resolveShiftAfterTask`:

- if a `pending` or `in_progress` task remains → `in_progress`;
- else, if at least one `done` task exists → `completed`;
- else (all tasks are `skipped`) → `cancelled`.

The update only applies to `planned` or `in_progress` shifts.

### 2.5 The 7-day rule

Two places, intentionally consistent:

- **request creation**: refused if
  `last_cleaned_at > now() - interval '7 days'`;
- **allocation**: a unit is `due` if
  `last_cleaned_at IS NULL OR last_cleaned_at <= now() - interval '7 days'`.

A unit cleaned at instant `T` is therefore refused until `T + 7 days`, then
becomes `due` again. The stamp is made only on **complete**, never on **skip**
nor on a shift closing.

---

## 3. `BuildPlan` — overview

`BuildPlan` is the pure entry point. Real pseudo-code:

```go
func BuildPlan(input PlanInput) Plan {
    if input.NMax <= 0 || len(input.Residences) == 0 {
        // rejects all the campus's requests, with no shift
        return plan
    }

    c := newPlanContext(input)
    morning, afternoon := c.initialHalfDayAlloc(input.NMax)
    c.optimizeHalfDays(morning, afternoon, 40)

    plan := c.buildHalfDays(morning, afternoon)
    if len(plan.NoCapacity) == 0 {
        return plan
    }

    // targeted phase 2
    moves, capReached := c.reallocateSurplus(morning, afternoon, 2*input.NMax)
    if moves == 0 {
        plan.NoCapacityBefore = len(plan.NoCapacity)
        return plan
    }

    final := c.buildHalfDays(morning, afternoon)
    if final is worse than plan {
        return plan // never regress
    }
    final.NoCapacityBefore = ...
    final.Phase2Moves = moves
    final.Phase2CapReached = capReached
    return final
}
```

The following sections detail each step.

---

## 4. Step 1 — `newPlanContext`

This step builds the indexes and aggregates used by all subsequent evaluations.

### 4.1 Indexes

For each residence:

- `unitsByID`: `unitID → UnitInput`;
- `unitResidence`: `unitID → residenceID`;
- `unitsByResidence`: `residenceID → []UnitInput`;
- `requestsByResidence`: `residenceID → []RequestInput` that are packable.

`resIDs` is sorted by increasing ID. This is essential: **no decision may depend
on the iteration order of a Go map**, otherwise the plan would not be
deterministic.

### 4.2 Sunday

```go
sunday := input.Date.Weekday() == time.Sunday
```

Sunday is **always** common-only: there is no more `AllowSunday` in `PlanInput`.

If `sunday` is true:

- `dueMinutes` of all residences stays at 0;
- no living request enters `requestsByResidence`.

Requests remain in `c.requests` to be rejected at the end, with reason
`no_shift` (unless an explicit reason exists).

### 4.3 Common minutes and due minutes

For each unit:

- if `Type.IsCommon()`:
  `commonMinutes[residence] += DurationFor(type)`;
- else, if `Due` and not Sunday:
  `dueMinutes[residence] += DurationFor(type)`.

Common areas therefore count **always**, whether due or not: they are cleaned
every day.

`dueMinutes` counts **all** due living units, even those that made no request.
This is the basis of inter-day fairness: a residence with many recently-cleaned
units weighs less the next day.

### 4.4 Retained requests

For each `RequestInput`:

- if its `UnitID` does not belong to the plan's residences → **totally
  ignored**: it is neither accepted nor rejected. This is the inter-campus
  safeguard;
- otherwise it enters `c.requests`;
- if `RejectReason` is non-empty (`stay_ended`, `expired`), it is not packed;
- if it is Sunday, it is not packed either;
- otherwise it enters `requestsByResidence[residence]`.

### 4.5 Tasks

Two task lists are prepared:

- **common**: one task per common unit, `RequestID = nil`, initial block
  `morning` (the block may be changed by balancing);
- **living**: one task per packable request, `RequestID` non-nil, block imposed
  by the request.

The `Duration` field is filled with `DurationFor`.

---

## 5. Step 2 — initial alpha allocation

### 5.1 Principle

Each residence receives a share of the effort:

```text
weight(k) = dueMinutes(k) + commonMinutes(k)
alpha(k) = weight(k) / sum(weights)
```

`NMax` whole operator-days are distributed among the residences.

### 5.2 `AllocateAlpha`

1. If `NMax <= 0`, returns an empty map.
2. Computes `weight` and `total`.
3. If `total <= 0`, returns an empty map.
4. Integer part:

   ```text
   n_k = floor(weight(k) * NMax / total)
   ```

5. Computes the remainders:

   ```text
   remainder_k = (weight(k) * NMax) % total
   ```

6. Distributes the leftover operator-days to the largest remainders.
7. On ties:
   - larger `commonMinutes` first;
   - then smaller `residenceID`.
8. Returns the map.

The result is deterministic and the sum equals `NMax` when `total > 0`.

### 5.3 Morning / afternoon initialization

`initialHalfDayAlloc`:

```text
morning   = AllocateAlpha(...)
afternoon = copy of morning
```

When `total > 0`, each block therefore sums to `NMax` separately. This is
consistent with the constraint "one operator = at most one shift per block". If
`total == 0`, `AllocateAlpha` returns an empty map and no shift is opened.

### 5.4 `ensureCommonHalfDays`

This repair guarantees that no residence has fewer half-days than its
**mandatory common areas** require.

`commonHalfDaysNeeded(k)`:

- takes the residence's common tasks;
- packs them alone, without living, in `PackResidenceBlocks(k, nil, common, 0, 0)`;
- returns the number of opened shifts.

Then, as long as a `receiver` residence has
`morning + afternoon < minDays`:

1. looks for a `donor` with the largest surplus
   `morning[donor] + afternoon[donor] - minDays[donor]`;
2. if there is none, gives up (the plan will likely be `OverBudget`);
3. moves one half-day from the donor's fullest block to the receiver's same
   block.

This step neither creates nor destroys half-days: it preserves the per-block
sum.

---

## 6. Step 3 — morning / afternoon local search

### 6.1 Goal

`optimizeHalfDays` performs at most **40 transfers** of one half-day between
residences. A transfer concerns one block at a time: a morning can be moved
without moving the afternoon.

The score is lexicographic:

1. **maximize the number of accepted living requests**;
2. **minimize the number of underfilled shifts**
   (`fill + travel < 210`).

### 6.2 `minDays` and move constraints

For each residence:

```text
minDays[k] = commonHalfDaysNeeded(k)
```

A move `(block, donor, receiver)` is valid if:

- `donor != receiver`;
- `alloc[donor] > 0`;
- after the move, the donor keeps at least `minDays[donor]` half-days in total;
- neither the donor nor the receiver becomes `OverBudget`.

### 6.3 Evaluating one residence

`evaluateResidence(residence, morning, afternoon)`:

1. `PackResidenceBlocks(residence, living, common, morning, afternoon)`;
2. `shifts := len(shifts)`;
3. `overBudget := shifts > morning + afternoon`;
4. `EnforceValidDays(shifts)` to merge/repair/balance;
5. counts:
   - `accepted`: living tasks still present;
   - `commonPlaced`: common tasks still present;
   - `underfilled`: non-empty shifts with `Effective() < 210`;
6. if `overBudget`, applies `accepted -= 1_000_000`: an infeasible state must
   never look attractive.

Results are cached by `(residence, morning, afternoon)`: the search re-evaluates
the same states often.

### 6.4 Loop

At each iteration:

1. computes the current score `(accepted, underfilled)` over all residences;
2. tries all moves:
   - for `half ∈ {morning, afternoon}`;
   - for each `donor`;
   - for each `receiver`;
3. keeps the strictly-better best move:
   - larger `accepted`;
   - or equal `accepted` and smaller `underfilled`;
4. applies the move;
5. stops if no move improves the score, or after 40 moves.

---

## 7. Step 4 — packing one residence

`PackResidenceBlocks(residenceID, living, common, nMorning, nAfternoon)` is the
heart of the filling.

### 7.1 Opening shifts

- `nMorning` `morning` shifts, slots `1..nMorning`;
- `nAfternoon` `afternoon` shifts, slots `1..nAfternoon`.

### 7.2 Reserving space for common areas

```text
commonMinutes = sum of common durations
total capacity = (nMorning + nAfternoon) * 240
livingCap = max(0, total capacity - commonMinutes)
```

This reserve prevents living from consuming the common areas' space.

### 7.3 Placing living

Living tasks are sorted by `Building`, `Floor`, `UnitCode`.

For each task:

1. if `livingPlaced + Duration > livingCap` → rejected (`no_capacity`);
2. otherwise `insertTask`:
   - only shifts of the request's **same block** are candidates;
   - `sortedFit` checks `fill + travel <= 240` after insertion and sorting;
   - chooses the shift with the **smallest resulting travel**, then, on ties, the
     one with the **largest current fill** (to fill bins before opening new
     ones);
3. if no shift fits → rejected (`no_capacity`).

### 7.4 Placing common areas

Common tasks are sorted by decreasing duration, then by code.

For each common task:

1. `insertCommon` first chooses the block with the **most remaining effective
   space**, then the other;
2. in that block, `insertTaskInBlock` applies the same rule as `insertTask`
   (minimal travel, then maximal fill);
3. if no room:
   - `displaceForCommon` tries to free room by removing a living task, **the
     shortest first**;
   - the displaced living task is then re-placed elsewhere in its block; if it no
     longer fits, it is rejected `no_capacity`;
   - if no victim allows the common to be placed, move on to the next shift;
4. as a last resort, opens **an extra shift** in the lightest block and puts the
   common there. This shift exceeds the budget `nMorning + nAfternoon` → the
   caller will mark the residence `OverBudget`.

### 7.5 Output

- empty shifts are removed;
- each shift is sorted by `Building`, `Floor`, `UnitCode`;
- returns `(shifts, rejectedLiving)`.

Common areas are **never** in `rejectedLiving`: they are either placed, or at
the origin of an extra shift / `OverBudget`.

---

## 8. Step 5 — valid day and consolidation

`EnforceValidDays(shifts)` processes each residence separately.

### 8.1 `mergeUnderfilled`

For each block:

1. collects non-empty shifts with `Effective() < 210`;
2. sorts them by increasing `Effective()`;
3. for each source shift, empties it:
   - each task is offered to `placeForMerge`;
   - living: only within its block;
   - common: any block;
   - `placeForMerge` chooses the non-empty shift with minimal travel then maximal
     fill;
4. if a living task cannot be re-placed → **rejected** (`no_shift`);
5. if a common task cannot be re-placed → it stays in the source shift (it is
   mandatory).

Shifts that became empty are removed.

### 8.2 `repairFill`

As long as a non-empty shift under 210 exists:

1. takes the least-filled shift;
2. looks for a task from another shift that:
   - fits in the low shift (`fill + travel <= 240`);
   - improves its `Effective()`;
   - does not drop the donor under 210 (unless it becomes empty);
3. moves the task giving the best gain;
4. stops if no move improves.

This is best-effort: a shift may stay under 210 if the total volume does not
allow better.

### 8.3 `balanceBlocks`

Goal: within a residence, morning and afternoon shifts differ by at most 1,
without exceeding the per-block budgets given to the packer.

1. counts `maxMorning`, `maxAfternoon` before consolidation;
2. separates shifts:
   - those carrying living have a **fixed** block;
   - common-only shifts are **free**;
3. computes a morning target:
   - at least `fixedMorning`;
   - at most `total - fixedAfternoon`;
   - bounded by `maxMorning` and `total - maxAfternoon`;
   - natural target `(total+1)/2`;
4. assigns free shifts to reach the target;
5. copies `task.Block = shift.Block` and renumbers slots per block.

This guarantees a residence does not turn an afternoon into an extra morning
beyond the budget.

---

## 9. Step 6 — global balancing

`balanceGlobally(shifts)` works on the whole campus.

- If `morning - afternoon > 1`, looks for a residence where `morning > afternoon`
  and a **common-only** shift in the morning block; flips it to afternoon.
- Symmetric if `afternoon - morning > 1`.
- Never touches a shift carrying living.
- If no flip is possible, renumbers and stops.

Goal: make global pairing possible (enough mornings and afternoons to form full
days), without breaking a residence's local balance.

---

## 10. Step 7 — assembling the plan

`buildHalfDays(morning, afternoon)`:

1. For each residence (sorted order):
   - if `morning+afternoon == 0`:
     - if `commonMinutes > 0` → `OverBudget`;
     - all its packable requests → `noCapacity`;
     - continue;
   - `PackResidenceBlocks` with the budgets;
   - if the number of returned shifts exceeds `morning+afternoon` →
     `OverBudget`;
   - living tasks rejected by the pack → `noCapacity`;
   - `EnforceValidDays` (living tasks dropped at this stage are not in
     `noCapacity`; they will end up `no_shift`);
   - adds the shifts to the plan.
2. `balanceGlobally` over all shifts.
3. Builds `accepted` from tasks with a `RequestID`.
4. For each request in `c.requests`:
   - if in `accepted` → `plan.Accepted`;
   - otherwise → `plan.Rejected`, with the explicit reason if one exists.
5. For each rejection:
   - if in `noCapacity` → `no_capacity`;
   - otherwise, if no reason → `no_shift`.
6. Sorts `Accepted` and `Rejected` by ID.

### 10.1 Rejection reasons

| Reason | Origin |
|---|---|
| `no_capacity` | the pack could not place the task in the residence (capacity, travel, common reserve), or the residence has no half-day |
| `no_shift` | the request found no place after consolidation, or it is a Sunday, or no other reason |
| `expired` | `scheduled_date < planned date` |
| `stay_ended` | stay not `active` or `end_date < planned date` |

### 10.2 `OverBudget`

`OverBudget` contains the residences whose mandatory common areas need more
half-days than the budget, or for which the pack had to open an extra shift.

`WritePlan` refuses any plan with a non-empty `OverBudget`, returning
`ErrPlanInfeasible`: better to write nothing than a plan that loses common
areas.

---

## 11. Step 8 — targeted reallocation phase 2

Phase 2 runs only if the initial plan contains at least one `no_capacity`.

### 11.1 Principle

Move one half-day from a residence **without rejections** to a residence that
still has rejections.

### 11.2 Inputs

- current `morning`, `afternoon`;
- `minDays[k] = commonHalfDaysNeeded(k)`;
- bound `maxMoves = 2 × NMax`.

### 11.3 Loop

At each iteration:

1. `rejectedCounts`: for each residence,
   `len(requestsByResidence) - eval.accepted` (clamped to 0);
2. chooses the **receiver** with the most rejections; if 0 → end;
3. tries each `half` and each `donor != receiver`:
   - `alloc[donor] > 0`;
   - the donor keeps `minDays[donor]`;
   - the donor has **no rejection**;
   - after the move, the donor loses no accepted request;
   - neither donor nor receiver becomes `OverBudget`;
   - the donor's and receiver's common areas all remain placed;
4. score:
   - `deltaAccepted` must be `>= 0`;
   - if `deltaAccepted == 0`, `deltaUnderfilled < 0` is required;
   - keeps the best `deltaAccepted`, then the best `deltaUnderfilled`;
5. applies the best move; increments `moves`.

The function returns `moves` and `capReached` (true if the `2×NMax` bound was
reached).

### 11.4 Final safeguard

After rebuilding:

- if the new plan has **more** `no_capacity` than the old one;
- or **more** `OverBudget`;

then the old plan is kept. Phase 2 can never degrade the plan.

### 11.5 Known limitation

Phase 2 chooses **the receiver with the most rejections** and stops if no donor
improves it. It does not try the second receiver. This is a local optimum, not a
global optimum.

---

## 12. Pairing

`PairShifts(shifts)`:

1. groups shifts by residence;
2. sorts each block by residence, block, slot, first-task code;
3. within each residence, pairs the first `min(morning, afternoon)` shifts:
   `pair[i] = (morning[i], afternoon[i])`;
4. the remaining mornings and afternoons are paired **across residences** in
   sorted order;
5. the shifts left over are **singles**.

A `Pair` represents a full day for an operator: morning + afternoon, possibly in
two different residences of the same campus. A `single` is an isolated
half-day.

Since shifts are now written **unassigned**, `PairShifts` no longer assigns a
common operator to the two blocks: it only fixes a deterministic insertion order
in `WritePlan` (pairs first, then singles). Actual operator assignment is done
later by a supervisor.

Property: the number of needed operators is `len(pairs) + len(singles)`. The
algorithm guarantees, via the local search and the balancing, that this number
does not exceed `NMax` when the plan is not `OverBudget`.

---

## 13. Persistence — `WritePlan`

`WritePlan(ctx, date, plan, supervisorID)` writes the plan for one campus and one
date. The `supervisorID` is passed by the caller (`scheduler-job`): it is the
first id of `Identity.ListHousekeeperSupervisors(campusID)`.

### 13.1 Immediate refusal

If `plan.OverBudget` is not empty, `WritePlan` returns `ErrPlanInfeasible`. No
shift is written.

### 13.2 Transaction and lock

1. `tx := pool.Begin()`;
2. loads `residenceID → campusID` (`loadResidenceCampus`);
3. groups shifts by campus;
4. for each campus, takes a PostgreSQL advisory lock:
   `cleaning-plan:<date>:<campusID>`;
5. checks whether a shift already exists for `(date, campus)` on one of the
   concerned campuses:
   - if yes → returns `ErrPlanAlreadyExists`.

The lock serializes two concurrent runs on the same campus/date pair. There is
**no more** `housekeeper_assignments` read: shifts are written unassigned.

### 13.3 Operator assignment

There is no more operator selection in `WritePlan`. Shifts are created with
`operator_id = NULL`; a supervisor assigns them later via `AssignShiftOperator`
(which validates the account in Identity then writes
`cleaning_shifts.operator_id` and, when applicable, the partner's
`housekeeper_assignments`). The `NMax` budget is therefore a planning cap: if the
number of active operators is too small, `WritePlan` does not fail for lack of
operators — the plan rejects requests (`no_capacity`), or becomes `OverBudget`
when the common areas do not fit.

### 13.4 Writing shifts

For each campus:

1. `PairShifts(shifts)` (only for a deterministic insertion order);
2. for each `Pair`: a `morning` shift then an `afternoon` shift;
3. for each `single`: a shift in its block.

`insertShift` writes:

```text
operator_id = NULL, supervisor_id, campus_id, shift_date,
start_time, end_time, status='planned', residence_id, block
```

With `08:00–12:00` for `morning` and `13:00–17:00` for `afternoon`.

### 13.5 Writing tasks

`insertBlock`:

1. inserts the shift;
2. `insertTasks`:
   - `task_order` starts at 1 for each shift;
   - initial cursor `08:00` or `13:00`;
   - for each task:
     - `travel = TravelMinutes(previous, current)` (0 for the first);
     - `planned_start = cursor + travel`;
     - `planned_end = planned_start + Duration`;
     - `cursor = planned_end`;
     - inserts `block`, `planned_start_time`, `planned_end_time`,
       `travel_seconds = travel*60`;
     - `status = 'pending'`;
     - `cleaning_request_id` = `NULL` for a common area, the ID otherwise.

The task order is `sortTasks`'s: `Building`, `Floor`, `UnitCode`. Travel is
therefore computed over this order, not a TSP order.

### 13.6 Updating requests

- **accepted**:

  ```sql
  UPDATE cleaning_requests
     SET status = 'scheduled'
   WHERE id = ANY($1)
     AND status = 'pending'
  ```

- **rejected**:

  ```sql
  UPDATE cleaning_requests
     SET status = 'rejected',
         rejected_at = now(),
         rejection_reason = $2
   WHERE id = ANY($1)
     AND status = 'pending'
  ```

  Grouped by reason. `rejected_by` is not filled by the scheduler: the column
  stays `NULL`, meaning "system decision".

### 13.7 Commit and summary

Everything is in a single transaction. On error, nothing is written.

`WriteSummary` returns:

- `Shifts`: number of half-day shifts;
- `Tasks`: number of tasks;
- `Scheduled`: number of accepted requests;
- `Rejected`: number of rejected requests.

### 13.8 "Idempotence"

The actual behavior is: **a second `WritePlan` for the same campus/date pair is
refused** with `ErrPlanAlreadyExists`. This is not idempotence in the sense
"replaying yields the same success", but an explicit refusal.

Operational consequence: the scheduler-job classifies `ErrPlanAlreadyExists` as
a **permanent error** (`isPermanentPlanError`) and **does not retry it** — a
duplicate run (restart + catch-up, or a second replica) is simply logged
"plan already exists, skipping".

---

## 14. Triggering — `scheduler-job`

There is no more binary or CLI flags. The plan is computed by the housing server
process, in `internal/scheduler-job`, launched as a goroutine if
`SCHEDULER_ENABLED=true` (`cmd/server/main.go`). The loop lives until the context
is cancelled (server shutdown); a panic is recovered and only stops the job, not
the API.

### 14.1 Configuration

| Variable | Default | Role |
|---|---|---|
| `SCHEDULER_ENABLED` | `false` | enables the job goroutine |
| `TIMEZONE` | `Africa/Casablanca` | timezone of the cutoffs |
| `BOOKING_WINDOW_START` | `20:00` | base of the closing time (start − 5 min) |
| `BOOKING_WINDOW_END` | `23:59` | upper bound of the booking window |
| `BOOKING_DATE_OFFSET_DAYS` | `1` | offset of the booking target date |

### 14.2 Daily loop (`Run`)

1. **Plan catch-up**: if the time is in `[07:00, 12:00)` (`catchUpWindow = 5 h`
   window), immediately runs the plan for the current day.
2. **Close catch-up**: closes stale shifts (`through = yesterday`, or `today` if
   today's closing time has already passed).
3. **Loop**: computes the next plan cutoff (07:00) and the next close cutoff
   (`bookingStart − 5 min`, i.e. 19:55 by default); runs whichever comes first;
   repeats.

### 14.3 Planning one campus (`planCampus`)

1. budget = `Identity.CountHousekeeperOperators(campusID)` (or the dev `?nmax=`);
2. `supervisors = Identity.ListHousekeeperSupervisors(campusID)`;
3. if budget `<= 0` → permanent error "no active housekeeper operators";
4. if no supervisor → permanent error "no active housekeeper supervisor";
5. `LoadPlanInput(campusID, date)`;
6. `input.NMax = budget`;
7. `plan := scheduler.BuildPlan(input)`;
8. `WritePlan(ctx, date, plan, supervisors[0])`.

### 14.4 Retries and permanent errors

`planCampusWithRetry` / `closeWithRetry`: **5 attempts**, exponential backoff
`5s` doubled each attempt, capped at `60s`.

`isPermanentPlanError` stops retries from the first attempt for:

- `ErrPlanAlreadyExists` (plan already written);
- `ErrPlanInfeasible` (common areas over budget);
- no active operators / no active supervisor;
- `model.ErrDirectoryMisconfigured` (Identity auth/token).

`ListCampuses` is itself retried (a transient failure at 07:00 must not lose the
day's planning for all campuses).

### 14.5 Dev endpoint

`POST /housing/dev/run-scheduler`, registered **only if `ENV=dev`**:

- Bearer auth required; role `worker` + (`housekeeper_supervisor` or
  `housing_manager`), status checked in Identity;
- optional parameters: `?date=YYYY-MM-DD` (default: tomorrow, local time) and
  `?nmax=` (1..10000) which replaces the Identity budget for all campuses;
- calls `PlanAllCampusesWithBudget` and returns one result per campus
  (`planned`, `already_exists`, or `failed` with the error).

## 21. Key function map

| Function | File | Role |
|---|---|---|
| `BuildPlan` | `plan.go` | full orchestration |
| `newPlanContext` | `plan.go` | indexes, Sunday, due/common minutes |
| `initialHalfDayAlloc` | `plan.go` | alpha + common repair |
| `ensureCommonHalfDays` | `plan.go` | minimum of common half-days |
| `optimizeHalfDays` | `plan.go` | 40-move local search |
| `evaluateResidence` | `plan.go` | one residence's score |
| `buildHalfDays` | `plan.go` | packing + consolidation + reasons |
| `reallocateSurplus` | `surplus.go` | targeted phase 2 |
| `PackResidenceBlocks` | `pack.go` | packing one residence |
| `insertTask` / `insertCommon` | `pack.go` | travel-aware placement |
| `displaceForCommon` | `pack.go` | free room for a common area |
| `EnforceValidDays` | `valid.go` | merge/fill/local balancing |
| `mergeUnderfilled` | `valid.go` | merge shifts < 210 |
| `repairFill` | `valid.go` | top up shifts under 210 |
| `balanceBlocks` | `valid.go` | per-residence morning/afternoon balance |
| `balanceGlobally` | `balance.go` | campus-wide global balance |
| `PairShifts` | `pair.go` | morning/afternoon pairing |
| `TravelMinutes` / `sortTasks` | `travel.go` | travel and task order |
| `AllocateAlpha` | `allocate.go` | alpha + largest remainders |
| `LoadPlanInput` | `repository/scheduler.go` | reading units/requests |
| `ListCampuses` | `repository/scheduler.go` | list of campuses (id, code) |
| `WritePlan` | `repository/scheduler_write.go` | transactional persistence (unassigned shifts) |
| `insertShift` / `insertTasks` | `repository/scheduler_write.go` | writing shifts/tasks |
| `CreateFromActiveStay` | `repository/cleaning.go` | request creation + 7 days |
| `StartTask` / `CompleteTask` / `SkipTask` | `repository/cleaning.go` | execution |
| `CloseStaleShifts` | `repository/cleaning.go` | closing stale shifts |
| `SetShiftOperator` | `repository/cleaning.go` | assign/unassign a shift |
| `resolveScheduledDate` | `service/cleaning.go` | booking window + offset |
| `Run` / `planCampus` | `scheduler-job/scheduler_job.go` | daily loop 07:00 / close, retries |
| `PlanAllCampusesWithBudget` | `scheduler-job/scheduler_job.go` | plan all campuses (dev endpoint) |
| `DevRunSchedulerHandler` | `handler/dev_scheduler.go` | `POST /housing/dev/run-scheduler` |
| `CountHousekeeperOperators` | `client/identity.go` | active operator budget |
| `ListHousekeeperSupervisors` | `client/identity.go` | list of active supervisors |

---

## 22. Glossary

- **Living**: habitable unit (`room`, `apart`).
- **Common**: common area (`corridor`, `kitchen`, `laundry`).
- **Due**: living unit not cleaned for at least 7 days.
- **Shift**: one operator's half-day (`morning` or `afternoon`).
- **Block**: synonym of half-day.
- **Pair**: morning + afternoon of the same operator.
- **Single**: unpaired half-day.
- **OverBudget**: residence whose mandatory common areas exceed the budget.
- **no_capacity**: rejection for lack of room in the residence.
- **no_shift**: rejection for lack of a valid shift after consolidation.
- **expired**: request whose date has passed.
- **stay_ended**: stay ended/non-active before the planned date.
