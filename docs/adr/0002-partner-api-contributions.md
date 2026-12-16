# ADR 0002 — Partner API contributions and challenges (slaissam)

- **Status:** Recorded
- **Date:** 2026-12-16
- **Related:** [ADR 0001 — Split the cleaning-partner API between Housing and Identity](0001-partner-api-split.md)

### slaissam (`@slaissam`)

**Contributions:** Identity partner endpoints (handler/service/repository), key generation helpers, partner migrations; partner-company CLI and tests; gateway partner auth, per-key limiter and snapshot poller; Nginx partner rate-limit configuration; Identity/Housing seed partner fixtures; OpenAPI contracts; error/security conventions.

**Design record:** the architecture decisions behind this work are in [ADR 0001 — Split the cleaning-partner API between Housing and Identity](0001-partner-api-split.md). The full ADR set is in `docs/adr/`.

**Challenges faced and how they were overcome:**

* **One trust boundary across three services.** The partner key had to work for operator endpoints in Identity and shift endpoints in Housing without either service handling the raw credential or letting clients forge a company/campus. The gateway became the only component reading `X-API-Key`; it strips client-supplied identity headers and injects trusted tenant headers only after validation (ADR 0001, [§3 "One key, validated once, at the gateway"](0001-partner-api-split.md)). A bug where the internal-token scope was stored under the wrong key type (silently skipping internal-token enforcement) was also fixed.
* **Wrong-key floods.** The first design, as written in ADR 0001 §3, hashed keys and called Identity's introspection endpoint on every cache miss, leaving invalid keys unrate-limited. The gateway now polls a hashed key-set snapshot from Identity every 10 seconds and validates keys in memory; it fails closed with `503` when the snapshot is cold or stale, and requires two consecutive empty polls before replacing a non-empty set. This supersedes the introspection design (ADR 0001, "Implementation update" of 2026-12-14). Layered mitigations (IP limits, request collapsing, concurrency cap, size limits, Nginx limit) were added. Trade-off: revocations take up to ~10 seconds to apply.
* **Routing and merge conflicts.** Partner routes kept `/api/v1` to match the contracts while older routes stripped it, and a broad partner route could swallow the Housing shifts route. Routing moved to a validated `routes.yaml` with per-route prefix handling and longest-prefix matching; partner paths bypass JWT and the campus limiter to spend only their per-key budget (ADR 0001, [§1](0001-partner-api-split.md) and "Implementation update after the `dev` merge").
* **Tenant isolation across the operator lifecycle.** The partner roster is the tenancy boundary, making another company's operator indistinguishable from a missing one. Deletes are idempotent `204`, offboarding reuses Identity's suspended status, and each state change and outbox event are written in one transaction with no secrets in events (ADR 0001, [§4 and §5](0001-partner-api-split.md)).
* **Invisible Housing shifts.** The partner-shifts query filtered on `housekeeper_assignments.partner_company_id`, which the assignment flow never stored. `partner_company_id` was exposed through Identity's gRPC lookup so Housing can consume it (the gRPC work was done by Hamza). The assignment/spec surface was then intentionally removed, consistent with the residence-blind rule in ADR 0001 [§2](0001-partner-api-split.md), and the remaining assignment-propagation gap is documented in ADR 0001 open question 2.

**Outcome:** checked manually with live Compose/Postgres flows for two companies covering spoofing, cross-tenant access, password rotation, offboarding and shift filtering, plus build/vet/test runs in all three Go modules; no automated endpoint or gateway tests exist yet.

**Hardest part:** the key-validation redesign, balancing fast revocation against load on Identity and failing closed safely.

## Companion documentation

- [public-api.md](../public-api.md) — concise module documentation and technical reference.
- [public-api-guide.md](../public-api-guide.md) — architecture and endpoint visuals, CLI key lifecycle (issuing, rotating, revoking), usage examples, and testing instructions.
- [ADR 0001 — Split the cleaning-partner API between Housing and Identity](0001-partner-api-split.md) — architecture decisions.
