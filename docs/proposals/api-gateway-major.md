# Turning the API Gateway into a Major (2 pts) — Proposal & Attack Plan

> Status: **proposal / not approved yet**
> Owner: _(to fill)_
> Decision needed from: pedagogie (custom Major spec must be pre-approved **before** coding)

---

## 0. Verdict first

You are right that **"we have a gateway" is not a module**. A plain
`httputil.ReverseProxy` with JWT pass-through is a *standard component*: it is
Minor-level at best (1 pt), and it is already consumed as evidence by the DevOps
"Microservices" Major, so claiming it again is double counting.

But there is one path where the gateway can legitimately carry **2 points**, and
it is not "the gateway". It is:

> **A configurable edge traffic-management and resilience control plane**,
> claimed as a **Custom Major**, where the gateway is the *runtime* and the
> contribution is the *policy engine + failure handling + measurable SLOs*.

The decisive detail: for a **custom** module you write the acceptance criteria
yourself and get them approved. So the risk is not "does it match the rubric" —
the risk is **"will the pedagogie approve the spec"**. That is why the first
deliverable is a one-page spec sent to staff **before** any code.

If staff refuses a custom Major, this plan collapses to a 1-pt Minor and you
should spend the 2 points elsewhere. **Do not start coding before that approval
is in writing.**

---

## 1. Why the current gateway can't be sold as-is

The evaluator will ask three questions. Answer them now, honestly:

| Question | Current answer | Verdict |
|---|---|---|
| What is new compared to a standard reverse proxy? | Route prefix → upstream, JWT check, Prometheus counters | Nothing new |
| Why 2 points and not 1? | Nothing justifies 2 | Fails |
| What technical complexity? | ~400 LOC of stdlib proxying | Fails |
| Is it distinct from the Microservices Major? | No — it's the textbook artifact of that module | Fails |

Current state (from the repo):

- `api-gateway/internal/proxy/proxy.go` — static route table defined in code,
  restart required to change it.
- `api-gateway/internal/middleware/auth.go` — JWT verification + public-route
  allowlist. Auth is already there, and it is **not** part of the claim.
- `api-gateway/internal/middleware/metrics.go` — Prometheus RED metrics only.
- `api-gateway/internal/proxy/error.go` — error handler.
- No rate limiting, no retries, no per-upstream timeouts, no circuit breaker,
  no load balancing (single target per service), no health-aware routing, no
  tracing, no canary, no config hot reload.

Additional weakness: if the claim is "we built a gateway", the obvious counter is
**"why not Traefik / Envoy / nginx?"** You need a pre-written answer to that
(section 5).

---

## 2. What a Major is actually graded on

Strip the wording; a Major is 2 points because it satisfies all five:

1. **Substantial** — multiple independent mechanisms, not one feature.
2. **Technically complex** — non-trivial algorithms/state machines, concurrency,
   failure modes.
3. **Integrated** — actually used by the running architecture, not a side demo.
4. **Defensible** — you can break it live and explain the recovery.
5. **Documented & tested** — ADRs, SLOs, load tests, chaos tests.

A Minor is *one* of these. A Major is a *system* of them. So the entire plan
below is "how to make each of the five true, and prove it with numbers".

---

## 3. The recommended claim

**Title:** *Edge Traffic Management & Resilience Platform*
**Category:** Custom Major (2 pts) — needs staff pre-approval
**One-line spec:** *A control-plane-configured API gateway that performs
per-tenant traffic shaping, health-aware load balancing, and fault isolation
across the microservices, with hot-reloadable policy and SLO-backed
observability.*

**In scope (the 5 pillars):**

| # | Pillar | What you implement | Why it's hard |
|---|---|---|---|
| 1 | **Dynamic routing + hot reload** | Route table in YAML/JSON loaded from disk/control API; `fsnotify` watch; validate → `atomic.Pointer[Table]` swap; last-known-good + rollback on invalid config; zero dropped in-flight requests | Atomic config swap under concurrency, validation, rollback semantics |
| 2 | **Per-route / per-tenant rate limiting** | Token bucket per API key + per IP + per route; Redis-backed Lua script for cluster-wide atomicity; local fallback if Redis dies; `429` + `RateLimit-*` headers; documented fail-open/fail-closed policy | Distributed atomicity, fairness, degraded-mode decision |
| 3 | **Fault isolation** | Per-upstream connect/response timeouts, context deadline propagation, retries **only** for idempotent methods with jittered exponential backoff + retry budget, circuit breaker (closed/open/half-open, sliding error window, min-requests), connection caps (bulkhead) | State machine, retry amplification, avoiding thundering herd |
| 4 | **Health-aware load balancing** | Multiple instances per service, active health checks + passive outlier ejection, least-connections or EWMA-latency selection, graceful drain on SIGTERM | No Kubernetes here: **you** implement what an Ingress controller normally gives you — this is a strength, say it out loud |
| 5 | **Edge observability** | OpenTelemetry tracing (W3C `traceparent` propagation, gateway + upstream spans), structured logs with request-id correlation, per-route RED metrics, Grafana SLO dashboard | Cross-service context propagation, cardinality control |

**Stretch (only if time):** canary / weighted routing with sticky user hashing
and metric-gated auto-rollback. Cut this first.

**Explicit non-goals:** TLS termination (nginx already does it), OAuth2
provider, WAF, service mesh, Kubernetes.

**Why this is not just "reimplementing Envoy":** the module is the *policy layer
you control* — tenant quotas, retry budget, canary gates — bound to *your*
services and *your* SLOs. Envoy gives primitives; the contribution is the
control plane and the failure policy. Put this in the ADR.

---

## 4. Anti-overlap map (write this on one slide)

This is the single most important artifact. It proves you are not double
counting.

| Capability | Claimed by | Gateway's role | Boundary sentence |
|---|---|---|---|
| Services, gRPC, inter-service calls | DevOps **Microservices Major** | Routes to them | "The gateway is *infrastructure for* the Microservices module; it is not the claimed artifact of it." |
| API keys, quotas, public docs, sandbox | **Public API Major** (if claimed) | Enforces keys/quotas at the edge | "The Major is the *public API product*; the gateway is one enforcement point, not the deliverable." |
| Dashboards, alerts, logs | **Monitoring / Observability module** | Emits traces/metrics | "The other module owns the monitoring stack; the gateway only emits signals." |
| JWT validation, authn | Existing gateway + User Management | Pass-through today | "Authn is pre-existing; it is not part of the 2 points." |

Rule of thumb: **if a capability is already required by another claimed module,
it cannot be part of this claim.** The 5 pillars above are chosen precisely
because none of them is required by Microservices, Public API, or Monitoring.

---

## 5. The evidence pack (this is what earns the points)

Code alone doesn't defend a Major. Ship these:

1. **ADR-0002 — "Gateway as edge platform"**: alternatives considered (nginx,
   Traefik, Envoy), decision, consequences. Include the "why not off-the-shelf"
   answer.
2. **Architecture diagram**: control plane (config) → data plane (request path)
   → upstreams, with failure points marked.
3. **Load test report (k6)**: 3 scenarios — steady (e.g. 500 RPS/5 min), spike
   (0→1500 RPS), soak (1 h). Table: RPS, p50/p95/p99, error rate, gateway
   overhead in ms, before vs after.
4. **Chaos report**: kill one upstream mid-load → 0 user-visible 5xx, breaker
   opens, traffic shifts; kill Redis → limiter degrades, documented behavior;
   push invalid config → rejected, old config still serving; inject 500 ms
   latency via toxiproxy → timeout + retry + breaker sequence visible in traces.
5. **SLO document**: availability target, latency target, error budget, what
   happens when burned.
6. **Runbook**: "breaker open", "upstream unhealthy", "config rejected" — 1 page
   each.
7. **Demo script** (8 min) + a **rehearsed live failure**.

**Target numbers to aim for** (adjust, but put numbers in the spec —
"substantial" becomes measurable): gateway overhead p99 < 5 ms at 1–2k RPS; 0
dropped requests during hot reload; 0 user-visible 5xx when one of N upstream
instances dies; breaker opens within 5 s of sustained 50% errors; recovery <
10 s.

---

## 6. Evaluation-day script

**What's new?**

> "Not the proxying. The control plane: hot-reloadable policy, per-tenant
> quotas, per-route circuit breaking with a retry budget, health-aware balancing
> without Kubernetes, and end-to-end tracing. Five independent failure-handling
> mechanisms, each with tests."

**Why 2 points and not 1?**

> "A Minor is one feature — e.g. rate limiting alone. Here there are five
> mechanisms, three stateful (limiter, breaker, health state), plus a config
> control plane and a chaos-tested SLO story. The before/after numbers are in
> the report."

**Isn't this the Microservices Major?**

> "No. Microservices is graded on service decomposition and inter-service
> communication. This is graded on edge policy and fault isolation. The overlap
> table is slide 3; staff approved it before we started."

**Why not Envoy?**

> "We benchmarked it. We needed policies tied to our tenant model and SLOs, and
> a control plane we could reason about and test. We implement the policy layer,
> not a general-purpose proxy. ADR-0002 has the comparison."

**Then break it live:** `docker stop` one upstream during a k6 run; show
dashboard, breaker state, traces, zero 5xx.

---

## 7. Execution plan (2 people, ~4 weeks, after approval)

| Week | Track A (data plane) | Track B (policy + proof) |
|---|---|---|
| 1 | Config schema + hot reload (atomic swap, validation, rollback) | Spec + ADR + anti-overlap slide → **staff sign-off**; k6 harness baseline |
| 2 | Timeouts, retries + budget, circuit breaker | Redis token bucket + Lua; `RateLimit-*` headers; degraded-mode tests |
| 3 | Health checks, LB selection, outlier ejection, graceful drain | OTel tracing + Grafana RED/SLO dashboard |
| 4 | Canary (stretch) | Load + chaos reports, runbook, demo rehearsal, buffer |

Order is deliberate: **cheapest-highest-signal first** (hot reload, breaker,
numbers), riskiest-last (canary). If you run out of time, you still have a
coherent 4-pillar Major.

**File layout:** `internal/routing/`, `internal/resilience/`,
`internal/ratelimit/`, `internal/telemetry/`, `config/routes.yaml`,
`test/load/`, `test/chaos/`. Keep `proxy.go` as the thin adapter; put policy in
separate packages so it's unit-testable — that also makes the "complexity"
visible in review.

---

## 8. Risks & fallbacks

| Risk | Mitigation |
|---|---|
| **Staff refuses custom Major** (most likely failure) | Ask in week 1. Fallback: claim Minor (1 pt) and reallocate the other point. Or fold the work into the Microservices Major as *strengthening evidence* (protects that 2 pts from being downgraded — still valuable). |
| "Double counting" accusation | Anti-overlap table approved before coding. |
| "Trivial / why not Envoy" | ADR with benchmark + explicit non-goals. |
| Scope creep | Freeze at 5 pillars; canary is the only stretch. |
| Two people collide on files | A owns data plane, B owns policy + tests; shared files only config schema, merged by one person. |
| Redis adds a failure domain | Limiter has local fallback + documented policy; test Redis-down scenario. |

---

## 9. Go / No-Go checklist (before writing code)

Answer yes to all five, otherwise don't claim it:

1. Staff approved the custom Major spec **in writing**.
2. The anti-overlap table is signed off by whoever owns Microservices / Public
   API / Monitoring.
3. You can name **five** mechanisms, not one.
4. You have a k6 + chaos plan with target numbers.
5. You have 4 weeks and a fallback if approval fails.

---

## 10. Bottom line for the pair

- **Do not** claim "we have an API gateway". That's a Minor, at best, and it
  collides with Microservices.
- **Do** claim a new capability: *edge traffic management & resilience*, 5
  pillars, SLOs, chaos-tested, control-plane-configured.
- **The gate is approval, not code.** One page to staff in week 1, or the whole
  plan is wasted.
- If approval fails: take the 1-pt Minor, or bank the work as evidence for the
  Microservices Major and find the 2 points elsewhere. Don't burn 4 weeks on a
  rejected claim.
