# campusplusplus

> ft_transcendence — a campus & housing management platform built as
> microservices (housing, identity, …).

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
  *every day, whatever the demand*, and are never rejected (0 rejections,
  proven). Capacity is reserved for them before answering students.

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
  no shift over 240, no task in two shifts, determinism) is checked in
  `tools/algo2_test.py`.

#### How it adds value to the project

- It automates the daily cleaning plan for **20 residences, ~5 740 units and
  113 operators** — work that is impossible to do manually every day.
- It makes the housing service functional end-to-end:
  request → plan → shift → task → completion.
- It is honest about its own quality: a measured **92 % coverage**, decomposed
  into −2.3 pts of structure and −5.7 pts of travel (the physical cost of
  walking, demonstrated by disabling travel in `algo2_test.py`).

#### Why it deserves Major module status

- **Substantial, not trivial.** A multi-constraint optimization pipeline
  (allocation → travel-aware packing → consolidation → pairing), specified in
  `docs/cleaning__algorithm.md` and tracked in `docs/algo2_vs_doc.md`.
- **Technical complexity, demonstrated.** An NP-hard problem solved with
  heuristics whose optimality gap is measured, not assumed; mandatory-constraint
  guarantees; a fairness mechanism across days.
- **Relevant.** It is the core of the housing service, not a bolt-on feature.
- **Reproducible.** `python3 tools/algo2_test.py` re-runs the correctness
  invariants and the cost decomposition.

