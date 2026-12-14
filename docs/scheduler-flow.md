# Scheduler Flow

Mermaid diagrams of the cleaning scheduler algorithm implemented in
`services/housing/api/internal/scheduler/`.

## 1. Main path: `BuildPlan`

```mermaid
flowchart TD
    Start(["BuildPlan(input)"]) --> Guard{"NMax <= 0<br/>or no residences?"}

    Guard -- Yes --> EmptyFilter["Filter requests to units in plan residences"]
    EmptyFilter --> EmptyReject["All filtered requests -> Rejected<br/>preserve preset reason (expired, stay_ended)"]
    EmptyReject --> ZeroCheck{"NMax <= 0 ?"}
    ZeroCheck -- Yes --> EmptyNoCap["All rejected -> NoCapacity<br/>reason = no_capacity"]
    ZeroCheck -- No --> EmptyReturn["Return empty Plan"]
    EmptyNoCap --> EmptyReturn

    Guard -- No --> Ctx["newPlanContext(input)"]
    Ctx --> Ctx1["Index units by residence, sort residence IDs"]
    Ctx1 --> Ctx2["Compute dueMinutes (due living units)<br/>and commonMinutes (common units)"]
    Ctx2 --> Ctx3["Sunday rule: ignore living backlog<br/>and don't pack living requests unless AllowSunday"]
    Ctx3 --> Ctx4["Filter requests to plan residences<br/>Build living tasks and common tasks per residence"]

    Ctx4 --> Alpha["initialHalfDayAlloc(NMax)<br/>AllocateAlpha(dueMinutes, commonMinutes, NMax)"]
    Alpha --> Alpha2["morning = afternoon = alpha allocation<br/>each half sums to NMax operator-days"]
    Alpha2 --> Ensure["ensureCommonHalfDays(morning, afternoon)"]
    Ensure --> EnsureLoop{"Residence lacks enough<br/>half-days for common areas?"}
    EnsureLoop -- Yes --> MoveFromSurplus["Move one half-day from largest-surplus donor<br/>to deficient receiver (same half as donor's fuller half)"]
    MoveFromSurplus --> EnsureLoop
    EnsureLoop -- No --> Optimize["optimizeHalfDays(morning, afternoon, 40)"]

    subgraph OPT["Local search: optimizeHalfDays"]
        direction TB
        O1["Evaluate all residences:<br/>PackResidenceBlocks + EnforceValidDays, cached by (res, morning, afternoon)"]
        O2["Try every move:<br/>one morning OR afternoon shift donor -> receiver<br/>donor alloc > 0, donor total-1 >= common minDays"]
        O3["Reject candidate if donor or receiver becomes overBudget"]
        O4["Score candidate by:<br/>max accepted living tasks,<br/>then min underfilled shifts"]
        O5{"Any improving move?"}
        O6["Apply best donor--, receiver++"]
        O7["Stop"]
        O1 --> O2 --> O3 --> O4 --> O5
        O5 -- Yes --> O6 --> O1
        O5 -- No --> O7
    end

    Optimize --> Build["buildHalfDays(morning, afternoon)"]

    subgraph BUILD["buildHalfDays"]
        direction TB
        B1["For each residence in sorted ID order"]
        B2{"morning+afternoon == 0?"}
        B3["Mark OverBudget if it has common areas<br/>all its requests -> noCapacity"]
        B4["PackResidenceBlocks(res, living, common, morning, afternoon)"]
        B5["If shifts > budget -> mark OverBudget<br/>packRejected living -> noCapacity"]
        B6["EnforceValidDays(shifts)<br/>merge underfilled, repair fill, balance blocks"]
        B7["Append merged shifts to plan"]
        B8["After all residences: balanceGlobally(plan.Shifts)<br/>relabel common-only shifts to morning/afternoon <= 1 diff"]
        B9["Classify Accepted / Rejected from shifts<br/>sort IDs"]
        B10["Rejected in noCapacity -> reason no_capacity<br/>otherwise keep preset reason or default no_shift"]
        B1 --> B2
        B2 -- Yes --> B3 --> B1
        B2 -- No --> B4 --> B5 --> B6 --> B7 --> B1
        B1 --> B8 --> B9 --> B10
    end

    Build --> HasNoCap{"len(plan.NoCapacity) == 0 ?"}
    HasNoCap -- Yes --> Return1["Return plan"]
    HasNoCap -- No --> SaveBefore["noCapacityBefore = len(plan.NoCapacity)"]
    SaveBefore --> Phase2["reallocateSurplus(morning, afternoon, 2*NMax)"]

    subgraph P2["Phase 2: targeted surplus reallocation"]
        direction TB
        R1["Compute rejectedCounts per residence via cached evaluation"]
        R2{"Any residence with rejected requests?"}
        R3["Pick receiver = residence with most rejected requests"]
        R4["Try moving one half-day from each donor:<br/>donor alloc > 0, donor keeps minDays for common,<br/>donor has 0 rejected, no overBudget,<br/>commonPlaced preserved on both sides,<br/>donor keeps all accepted requests"]
        R5["Allow only if deltaAccepted > 0,<br/>or deltaAccepted == 0 and deltaUnderfilled < 0"]
        R6{"Improving move found?"}
        R7["Apply best donor--, receiver++<br/>moves++"]
        R8["Stop: return moves, capReached=false"]
        R9{"Reached 2*NMax moves?"}
        R10["Stop: return moves, capReached=true"]
        R1 --> R2
        R2 -- No --> R8
        R2 -- Yes --> R3 --> R4 --> R5 --> R6
        R6 -- Yes --> R7 --> R9
        R9 -- Yes --> R10
        R9 -- No --> R1
        R6 -- No --> R8
    end

    Phase2 --> MovesZero{"moves == 0 ?"}
    MovesZero -- Yes --> Return2["Return initial plan<br/>with NoCapacityBefore set"]
    MovesZero -- No --> FinalBuild["final = buildHalfDays(morning, afternoon)<br/>with mutated allocation"]
    FinalBuild --> Worse{"final.NoCapacity > noCapacityBefore<br/>OR final.OverBudget count increased?"}
    Worse -- Yes --> Discard["Discard final plan<br/>return initial plan with NoCapacityBefore"]
    Worse -- No --> Keep["Return final plan<br/>NoCapacityBefore, Phase2Moves, Phase2CapReached set"]

    Return1 --> Post["PairShifts(plan.Shifts)<br/>same-residence pairs first, then cross-residence leftovers -> singles"]
    Keep --> Post
    Post --> Write["WritePlan: persist shifts, tasks, update requests"]
```

## 2. Packing + valid-day consolidation detail

```mermaid
flowchart TD
    PackStart(["PackResidenceBlocks(res, living, common, nM, nA)"]) --> Clamp["Clamp nM, nA >= 0<br/>Create nM morning + nA afternoon shifts"]
    Clamp --> Cap["livingCap = (nM+nA)*240 - commonMinutes<br/>floor at 0"]
    Cap --> SortLiving["Sort living tasks by building, floor, unitCode"]
    SortLiving --> LivingLoop{"Next living task?"}

    LivingLoop -- Yes --> LivingCapCheck{"livingPlaced + duration<br/>> livingCap?"}
    LivingCapCheck -- Yes --> LivingReject["Reject living task"]
    LivingReject --> LivingLoop
    LivingCapCheck -- No --> LivingInsert["insertTask:<br/>own block only, fit <= 240 incl travel,<br/>choose lowest travel then highest fill"]
    LivingInsert --> LivingInsertOK{"Inserted?"}
    LivingInsertOK -- Yes --> LivingPlaced["livingPlaced += duration"] --> LivingLoop
    LivingInsertOK -- No --> LivingReject

    LivingLoop -- No --> SortCommon["Sort common tasks:<br/>duration desc, then unitCode"]
    SortCommon --> CommonLoop{"Next common task?"}
    CommonLoop -- Yes --> InsertCommon["insertCommon:<br/>try block with most spare capacity first,<br/>then the other block; fit <= 240 incl travel"]
    InsertCommon --> CommonOK{"Inserted?"}
    CommonOK -- Yes --> CommonLoop
    CommonOK -- No --> Displace["displaceForCommon:<br/>remove a living task (shortest first),<br/>place common; re-place victim or reject it"]
    Displace --> Displaced{"Displaced successfully?"}
    Displaced -- Yes --> CommonLoop
    Displaced -- No --> ExtraShift["Open one extra shift in lighter block<br/>-> causes OverBudget if beyond budget"]
    ExtraShift --> CommonLoop

    CommonLoop -- No --> PackOut["Drop empty shifts, sort tasks<br/>Return shifts + rejected living tasks"]
    PackOut --> Valid["EnforceValidDays(shifts) per residence"]

    subgraph VALID["EnforceValidDays / consolidateResidence"]
        direction TB
        V0["Record maxMorning, maxAfternoon budgets"]
        V1["mergeUnderfilled:<br/>process shifts with Effective < 210, least filled first"]
        V2["Move each task to another non-empty shift<br/>(living stays in block, common may move)<br/>common stays in source if unplaceable;<br/>living rejected if unplaceable"]
        V3["repairFill:<br/>while a shift is underfilled,<br/>move best donor task into it;<br/>donor stays >= 210 or becomes empty"]
        V4["balanceBlocks:<br/>label living-free shifts to bring morning/afternoon close,<br/>within original maxMorning/maxAfternoon budgets"]
        V5["Renumber OperatorSlot per residence and block"]
        V0 --> V1 --> V2 --> V3 --> V4 --> V5
    end

    Valid --> GlobalBalance["balanceGlobally(plan.Shifts):<br/>flip common-only shifts until global<br/>morning/afternoon differs by <= 1<br/>then renumberBlocks"]
```

## Path summary

1. **Guard / trivial cases** — If there is no operator budget or no residence, produce a plan with every valid-scope request rejected; `NMax <= 0` marks them `no_capacity`.
2. **Context building** — Index units by residence, compute due/common minutes, apply the Sunday rule, and turn eligible requests into living tasks.
3. **Initial allocation** — `AllocateAlpha` distributes `NMax` operator-days proportionally to `dueMinutes + commonMinutes`, using largest remainders for leftover days. Both halves initially receive the same allocation; `ensureCommonHalfDays` repairs any residence that cannot fit its mandatory common areas.
4. **Local search** — Up to 40 moves transfer one morning or afternoon shift between residences, preserving each half's total and keeping each residence above its common-area minimum. It maximizes accepted living requests, then minimizes underfilled shifts, rejecting any over-budget state.
5. **Packing** — Each residence packs living tasks first (reserving common-area capacity), then common tasks (displacing living tasks if necessary). `EnforceValidDays` merges underfilled shifts, repairs fill, and balances blocks; `balanceGlobally` evens morning/afternoon counts across the whole plan.
6. **Classification** — Tasks present in final shifts become `Accepted`; the rest become `Rejected`, with `no_capacity` when packing rejected them and `no_shift` otherwise.
7. **Phase 2 repair** — Only if capacity rejections remain, `reallocateSurplus` moves real surplus half-days from residences with zero rejected requests to the most-affected receiver. The result is kept only if it does not increase `NoCapacity` or `OverBudget`.
8. **Pairing / persistence** — `PairShifts` pairs morning and afternoon shifts into operator-days, and `WritePlan` persists the plan.
