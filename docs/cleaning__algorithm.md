# Cleaning scheduling algorithm

> **Implementation status (2026-12-09).**
> This page now describes the algorithm that is **implemented** in
> `services/housing/api/internal/scheduler`, and states clearly what it does
> **not** cover. The original live-admission design (Algorithm 1) is kept as
> [Annexe A](#annexe-a--original-live-design-not-implemented) for traceability;
> it is not shipped.
>
> Shipped model:
>
> - a **batch at the 07:00 cutoff**, not live admission;
> - students book between **20:00 and 23:59** local time, for **tomorrow**;
> - the pending queue **is** the waiting list: requests stay `pending` until
>   07:00, then become `scheduled` or `rejected` (`no_capacity`, `no_shift`,
>   `stay_ended`, `expired`);
> - **one shift = one operator half-day** (morning 08:00–12:00 or afternoon
>   13:00–17:00), 240 working minutes;
> - allocation by the alpha share plus a half-day local search, travel-aware
>   packing, consolidation (`fill + travel >= 210`) and global pairing;
> - the 7-day rule is rolling from `dorm_units.last_cleaned_at`; Sunday is
>   common-only.
>
> The API lifecycle is in `docs/housing-cleaning-request.md`, the decision log
> in `docs/algo2_backend.md` and the remaining gaps in `docs/algo2_vs_doc.md`.

## Code map

| Concept | Code |
|---|---|
| durations, shifts, tasks, plan | `internal/scheduler/model.go` |
| alpha allocation (largest remainder) | `internal/scheduler/allocate.go` |
| half-day local search | `internal/scheduler/plan.go` (`optimizeHalfDays`) |
| packing (living first, common in the holes) | `internal/scheduler/pack.go` (`PackResidenceBlocks`) |
| consolidation / valid day | `internal/scheduler/valid.go` (`EnforceValidDays`) |
| global morning/afternoon balance | `internal/scheduler/balance.go` |
| pairing | `internal/scheduler/pair.go` |
| travel model | `internal/scheduler/travel.go` |
| persistence, planned start/end | `internal/repository/scheduler_write.go` |
| 07:00 trigger, retries, catch-up | `cmd/scheduler` |

## Problem statement

Every day, the housing service must clean many spaces spread across several residences. These spaces fall into two categories:

- **Living Units:** rooms and apartments.
- **Common Areas:** corridors, kitchens and laundry rooms.

Each cleaning is a **task** with an estimated duration. Tasks are carried out by **housekeeper operators**. A working day is split into two half-day blocks separated by a fixed break:

|Period|Time|Working minutes|
|---|---|---|
|Morning block|08:00–12:00|240|
|Break|12:00–13:00|0 (same for all operators)|
|Afternoon block|13:00–17:00|240|

The system produces **one ordered list of tasks per half-day shift**. Since one operator works at most one morning and one afternoon block, an operator-day provides **D = 480 minutes** and the operator budget `N` caps **each block independently**:

$$ T_{\text{tot}} = N \times 480 = 2N \times 240. $$

The **system** pursues three goals:

1. **Feasibility (mandatory):** every accepted task fits within the available half-day shifts.
2. **Proximity:** the tasks of one shift should be close to each other. Tasks may lie in different buildings of the same residence, and walking between them consumes time.
3. **Fairness:** residences should not be starved over several days (cross-day fairness). Per-operator equality of workload is not enforced in v1; see [Limitations](#7-limitations).

---

## 1. Tasks and duration

Each task has a code such as `R12A2-kit` or `R9A2-1`: residence 12, building A, floor 2, then the unit (`room number`, `kit`, `corr` or `apartN`).

The task type fixes its average time (ATT). These are averages and serve only as an initial estimate.

|Task type|Average time|
|---|---|
|Room|30 min|
|Apartment|60 min|
|Corridor|15 min|
|Kitchen|45 min|
|Laundry|50 min|

**Living Units** are cleaned **at most once every 7 days**, counted from the day of the last cleaning rather than from a calendar week. The service refuses a request for a unit cleaned less than 7 days ago (`409 cleaning_too_soon`), and the unit keeps its quota. Implementation detail: `dorm_units.last_cleaned_at` is stamped when a task completes; the "due" flag used by the allocation is `last_cleaned_at IS NULL OR last_cleaned_at <= now() - 7 days`.

**Common Areas** are cleaned every day and are tasks from the start; they are never requested. They are **mandatory**: the packer never drops one. If a residence cannot fit them, the whole plan is refused as infeasible (`OverBudget`) rather than silently losing common areas.

### Sunday

Sunday is **common-only**: request creation refuses a Sunday target (`422 sunday_no_living`), and the scheduler ignores any living backlog on a Sunday. Corridors, kitchens and laundries are still planned.

---

## 2. Feasibility

`N` is the number of operators **available on the day being planned** (currently: distinct operators assigned to at least one residence of the campus; absences are not modelled). With `D = 480` minutes per operator-day, a first (loose) bound is:

$$ T_{\text{tot}} = N \times D = 2N \times 240. $$

The time required for the day's work is the sum of all Living Unit tasks **plus** all Common Areas time:

$$ T_r = \sum_{i=1}^{m} t_i + \sum_{k=1}^{K} C_k. $$

This check is a **necessary condition only**. The implemented plan is feasible under much stronger constraints:

1. **Per block:** for every shift, `fill + travel <= 240`. Travel is explained in [§5 C4](#c4-sequence-and-travel).
2. **Per block, campus-wide:** the number of morning shifts and the number of afternoon shifts are each at most `N`, because one operator works at most one shift per block. This is a hard invariant of `BuildPlan` and the reason `WritePlan` can always find one operator per shift.
3. **Valid day:** a non-empty shift must reach `fill + travel >= 210`, unless the workload cannot fill it (see [§6.3](#63-consolidation-and-balance)).
4. **Common areas:** `C_k` is reserved before answering living requests, and common tasks are never rejected.

The alpha allocation below is computed on the real durations (`due(k)` living units plus `C_k`), not on a daily quota.

---

## 3. Estimating the team size (rough estimate)

This section gives a quick upper-level estimate of how many operators are needed in total. It treats all residences as a single pool of work and ignores where tasks are located, travel time and the valid-day threshold, so it is a **lower bound**.

Consider 5 residences of 5 floors each, giving $5 \times 5 = 25$ floors. Each floor has 3 kitchens and 45 rooms:

$$ N_{\text{kitchens}} = 25 \times 3 = 75 \qquad N_{\text{rooms}} = 25 \times 45 = 1125 $$

Kitchens are cleaned 7 times a week, so all 75 are cleaned every day. Rooms are cleaned once a week, so the daily number of rooms is:

$$ \frac{1125}{7} \approx 160 \text{ rooms per day} $$

(Because cleaning is driven by requests and the 7-day clock rather than a daily quota, this rounding does not lose rooms: a unit not cleaned today remains due and is cleaned later.)

The daily workload, using average times of 30 min per room and 45 min per kitchen, is:

$$ T_r = 160 \times 30 + 75 \times 45 = 4800 + 3375 = 8175 \text{ min} $$

Dividing by the operator-day duration $D = 480$ gives the minimum number of operators:

$$ N_{\min} = \left\lceil \frac{T_r}{D} \right\rceil = \lceil 17.03 \rceil = 18. $$

With 17 operators, $T_{\text{tot}} = 17 \times 480 = 8160$ min, which is 15 minutes short. Corridors, laundry, check-outs, travel time and the 210-min valid-day rule push the real number higher.

---

## 4. Distributing operators across residences

### 4.1 Alpha share (implemented)

The day's workload is divided among the $K$ residences by shares $\alpha_k$, with each share between 0 and 1 and the shares summing to 1:

$$ \sum_{k=1}^{K} \alpha_k = 1. $$

At the start of the algorithm, $\alpha_k^{0}$ is residence $k$'s share of the day's **total work**: its Living Units still due **plus** its Common Areas.

$$ \alpha_k^{0} = \frac{\sum_{u \in \text{due}(k)} t_u + C_k}{\sum_{j=1}^{K}\left[\sum_{u \in \text{due}(j)} t_u + C_j\right]} $$

where:

- $\text{due}(k)$ is the set of Living Units in residence $k$ whose last cleaning was 7 or more days ago (on Sunday, $\text{due}(k) = \emptyset$),
- $t_u$ is the actual duration of unit $u$,
- $C_k$ is the constant Common Areas time of residence $k$.

The share uses **all due units**, whether or not they are eventually requested; the acceptance test then filters the actual requests without altering $\alpha_k^0$.

**Example.** With 5 residences of 100 rooms each, on day one all 500 rooms are due and every residence receives 20%. On day two the shares differ: if 25 rooms were cleaned in one residence and only 13 in each of the others, the first residence has fewer due rooms and therefore a smaller share of the Living Unit work (its Common Areas share stays the same).

### 4.2 Integer allocation (implemented)

Each residence is served by a whole number of operator-days $n_k$:

$$ n_k \in \mathbb{N} \qquad \sum_{k=1}^{K} n_k = N. $$

The implementation (`AllocateAlpha`) gives each residence the integer part $\lfloor \alpha_k^{0} N \rfloor$, then assigns the leftover operator-days one each to the residences with the largest fractional part. Ties are broken by **larger Common Areas time $C_k$**, then by **smaller residence index** (deterministic).

$\alpha_k = n_k / N$ is used only for reporting; the algorithm works with the integer counts.

### 4.3 Degraded mode when $N < K$

The original specification deferred a zero-operator residence's common areas to the next day. This is **not implemented**. The scheduler marks such a residence `OverBudget` and `WritePlan` refuses the whole plan with an explicit error, because a plan without mandatory common areas would be misleading. Operationally, $N < K$ is treated as a configuration error.

### 4.4 Half-day local search (implemented; replaces the FCFS operator move)

Morning and afternoon are allocated independently: each starts from $n_k$ and a half-day can be moved on its own. The search (`optimizeHalfDays`) tries every transfer of one morning or one afternoon half-day from a donor residence to a receiver, keeps the best move, and repeats at most **40 moves** (the same bound as the Python reference).

A candidate move is discarded when:

- it would take the donor below the half-days its common areas actually need (`commonHalfDaysNeeded`, computed by packing the common tasks alone);
- it makes the donor or receiver over budget.

Moves are scored lexicographically:

1. maximise the number of **accepted living requests**;
2. then minimise the number of **under-filled shifts** (`fill + travel < 210`).

This replaces the specification's "move one operator, first come first served" rule: the search is demand-driven and bounded, and it moves half-days rather than whole operators. On the real campus layout the search accepts **+75 requests** over the plain alpha allocation (908 → 983 on the 5 740-unit layout).

#### Targeted surplus reallocation (phase 2)

When the plan still has `no_capacity` rejections after the 40-move search, a second, targeted phase (`reallocateSurplus`) moves half-days from residences that have **no rejected request** and spare half-days to residences that still have rejected requests.

- It is a repair phase: the alpha allocation and the 40-move search are unchanged.
- A donor must keep enough half-days for its mandatory common areas and must not lose one of its own accepted requests.
- A move is kept only if it increases the number of accepted living requests (or, at equal accepted, reduces under-filled shifts).
- It is bounded by `2 × NMax` moves; `plan.txt` reports `phase2 moves` and `no_capacity: before → after`.

On a deliberately concentrated demo (500 apartments in R1–R4) the phase moved 36 half-days and reduced `no_capacity` from 280 to 145. On the normal spread layout it does not run because no `no_capacity` remains.

### 4.5 Batch queue (implemented; replaces live admission)

The original design admitted requests live from 20:00 to 07:00 and kept a separate waiting list with FCFS moves. The shipped system is a **batch at the 07:00 cutoff**:

- all `pending` requests for the day are loaded at once;
- each request is either accepted (`scheduled`, one task per request) or rejected with a reason;
- the `pending` queue therefore **is** the waiting list; there is no live admission and no FCFS operator move;
- a rejected request releases its unit, which can ask again on a later day.

The batch keeps the algorithm deterministic and auditable, at the cost of not giving the student real-time feedback.

### 4.6 Packing policy (implemented; "living first, common in the holes")

The specification admitted common areas first. The implementation reserves their time `C_k` but packs **living requests first**, then inserts the common tasks into the remaining holes. If a common task cannot fit, the packer displaces the shortest living task of a shift; that living task is re-placed elsewhere or reported `no_capacity`. This maximizes student service while keeping common areas mandatory.

---

## 5. Morning and afternoon bookings

### 5.1 The residence's capacity

Residence $k$ has $n_k$ operator-days, i.e. $n_k$ morning and $n_k$ afternoon half-days:

|Capacity|Symbol|Value|
|---|---|---|
|Total work|$T^{\max}$|$n_k \times 480$|
|Morning Living Units|$T_M^{\max}$|$n_k \times 240$|
|Afternoon Living Units|$T_A^{\max}$|$n_k \times 240$|

### 5.2 The state the engine keeps

Three running totals track what is already admitted:

$$ T^{\text{used}}, \qquad T_M^{\text{used}}, \qquad T_A^{\text{used}}. $$

- $T^{\text{used}}$ counts **all** admitted work: Common Areas + Living Units of both windows.
- $T_M^{\text{used}}$ counts **only** admitted morning Living Units.
- $T_A^{\text{used}}$ counts **only** admitted afternoon Living Units.

Common Areas count **only** against $T^{\text{used}}$. They do not count against $T_M^{\text{used}}$ or $T_A^{\text{used}}$, because they carry no window and may be placed in either block.

At initialization, Common Areas are admitted first:

$$ T^{\text{used}} = C_k, \qquad T_M^{\text{used}} = 0, \qquad T_A^{\text{used}} = 0. $$

This registers the mandatory common time. The packer then fills living requests first and inserts the common tasks into the holes (§4.6); the totals above are the bookkeeping view of the same rule.

### 5.3 The batch

A batch $B$ is a set of waiting tasks for residence $k$. It is split into three parts:

- $M(B)$: morning Living Unit tasks
- $A(B)$: afternoon Living Unit tasks
- $K(B)$: Common Area tasks (no window)

Its total duration is

$$ t(B) = \sum_{i \in M(B)} t_i + \sum_{i \in A(B)} t_i + \sum_{i \in K(B)} t_i. $$

In the implementation, the conditions below are checked **incrementally**, task by task, on the shift being filled (the "batch" is the set of tasks already admitted to that shift), rather than on an explicit batch object.

### 5.4 The four admissibility conditions

A batch $B$ is **admissible** if and only if **all four** conditions hold.

#### (C1) Total capacity

$$ T^{\text{used}} + t(B) \le T^{\max} $$

#### (C2) Morning capacity

$$ T_M^{\text{used}} + \sum_{i \in M(B)} t_i \le T_M^{\max} $$

#### (C3) Afternoon capacity

$$ T_A^{\text{used}} + \sum_{i \in A(B)} t_i \le T_A^{\max} $$

#### (C4) Sequence and travel

For every shift, with tasks ordered by building, floor and unit code:

$$ \sum_{i \in \text{shift}} t_i + \sum_{i=2}^{|\text{shift}|} \text{travel}(i-1, i) \le 240. $$

The travel estimate is:

- same building: `1 min` per floor difference;
- different buildings: `1 min` per building index difference `+ 1 min` per floor difference;
- capped at **10 min**.

A living task may only be placed in the block requested by the student. Common areas are flexible and may be placed in either block.

### 5.5 Valid day

A non-empty shift is **valid** when

$$ \text{fill} + \text{travel} \ge 210. $$

Under-filled shifts are consolidated: their tasks are moved into another shift of the same block (living) or of any block (common). A living task that cannot be moved is rejected as `no_shift`; a common task stays where it is (it is mandatory). The threshold is a product rule, not part of the original specification; it exists so that operators get useful half-days instead of many nearly empty shifts.

### 5.6 Pairing

Pairing is **global per campus**: morning and afternoon shifts are paired (same residence first, then across residences) so that one operator works one morning and one afternoon. Because a shift row is a half-day (migration 0011), the same operator may work a morning in one residence and an afternoon in another; the only hard constraint is the same campus, and the database enforces one row per `(operator, date, block)`.

Leftover blocks are **singles**: one operator works only that half-day. Since each block is capped at `N`, pairing always needs at most `N` distinct operators; a plan that would need more is refused before writing.

### 5.7 Stopping condition and output

The run stops when:

- the local search reaches 40 moves or no candidate move improves the score;
- every task has been offered to every compatible shift (packing is a single greedy pass per task);
- consolidation cannot top up any under-filled shift.

The output is a `Plan`: ordered half-day shifts, accepted request ids, rejected request ids with a reason, and a list of `OverBudget` residences. `WritePlan` then persists it in one transaction: one `cleaning_shifts` row per half-day with `planned_start_time` (08:00 or 13:00) and, for each task, `planned_end_time` and `travel_seconds`. The write is idempotent per `(campus, date)` (advisory lock + existence check).

---

## 6. Implementation walkthrough (replaces "Algorithm 2: to be written")

The shipped algorithm is the concrete Algorithm 2 plus a share of Algorithm 1's allocation:

### 6.1 Allocation

Compute `due(k)` and `C_k`; apply the alpha share and largest remainder; then run the half-day local search. Sunday zeros the living backlog.

### 6.2 Packing

For each residence:

1. open `n_k` morning and `n_k` afternoon shifts;
2. reserve `C_k` minutes of living capacity;
3. insert living tasks (sorted by building, floor, unit code) with travel-aware trial insertion into their block;
4. insert common tasks (largest first) into the block with the most spare capacity;
5. if a common task does not fit, displace the shortest living task and re-place it elsewhere, or reject it `no_capacity`;
6. as a last resort, open an extra shift for a common task and flag the residence `OverBudget`.

### 6.3 Consolidation and balance

Merge under-filled shifts, repair the fill of what remains, then label common-only shifts so that morning and afternoon differ by at most one **without exceeding the per-block budget**. A global pass balances the campus so that pairing can form full operator-days.

### 6.4 Pairing and persistence

Pair shifts per campus, assign operators from the campus pool, and write the ordered tasks with their planned start/end times. Requests are updated to `scheduled` or `rejected` with their reason in the same transaction.

### 6.5 Measured behaviour

- Go suite, 30 randomized 6-day weeks on the real campus layout: **93.8–94.2 % weekly coverage**, **99.9–100 % valid shifts**;
- scale: **5 740 requests, 226 half-day shifts, ~44 ms** per plan (`TestScale`);
- Python reference (`tools/algo2_test.py`, different demand generator): **92 % coverage**, decomposed into **−2.3 pts of structure** and **−5.7 pts of travel**.

The two harnesses do not use the same demand generator, so the numbers are not directly comparable; the Go suite is the floor of the shipped implementation, the Python harness is the optimality-gap analysis.

---

## 7. Limitations

- **Absences** are not modelled: `N` is the number of assigned operators, not the number present on the day.
- **Per-operator workload equality** is not measured or optimized. Alpha provides fairness **across days and residences**. Within a day, an operator with a pair works 480 min while a single works 240 min; the global balance keeps singles rare but does not remove them.
- **No live admission, no FCFS, no separate waiting-list table**: the pending queue is the queue and the decision happens at 07:00.
- **Travel is an estimate**, not a routing problem: tasks are ordered by building/floor/code, not solved with a TSP heuristic inside each shift.
- **Building codes must be single letters** (`A`…`Z`) for the building-distance estimate; other schemes degrade to the floor term.
- **Common areas are all-or-nothing**: if a residence's common areas cannot fit its budget, the plan is refused rather than partially scheduled.

---

## Annexe A — Original live design (not implemented)

The original specification described a live Algorithm 1 running from **20:00 to 07:00**, followed by a separate Algorithm 2 at 07:00. The implemented system is a **single batch at 07:00**; the following points of the original design are deliberately out of scope:

- live admission of requests between 20:00 and 07:00;
- a separate waiting-list table and FCFS admission;
- "move one operator" from a residence that fits in $n_k - 1$ shifts to the residence of the oldest waiting request;
- common areas admitted before living requests;
- feasibility as $T_{\text{tot}} \ge T_r$ without travel;
- an unspecified C4 and stopping condition.

The full original text is preserved in git history (commit `15dd32f`, "adding the algo documentation"). The shipped deviations are tracked in `docs/algo2_vs_doc.md`.
