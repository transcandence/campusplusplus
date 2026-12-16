# 5. Rate limiting

Campus++ limits traffic at three places. The gateway owns two of them.

```mermaid
flowchart LR
    C(["client"]) --> N["nginx<br/>/api/v1/partner/ only<br/>20 req/s per IP · burst 40"]
    N --> PA["Gateway · PartnerAuth<br/>per partner key<br/>60 / min · burst 60"]
    PA --> RL["Gateway · RateLimiter<br/>per user id<br/>100 burst · 10 / s"]
    RL --> UP(["services"])
```

| Limiter | Key | Applies to | Code |
|---|---|---|---|
| nginx `limit_req` | client IP | `/api/v1/partner/` | `infra/compose/nginx/nginx.conf` |
| Partner limiter | partner key id | `/api/v1/partner*` | `internal/ratelimit/partner_ratelimit.go` |
| User limiter | `X-User-Id` | every authenticated, non-partner, non-public route | `internal/middleware/ratelimit.go` |

Public routes (login, register, ...) are **not** limited by the gateway. Identity limits login attempts itself (`RATE_LIMIT_LOGIN_PER_MIN=10`).

## 5.1 Token bucket, the shared idea

Both gateway limiters use a **token bucket**:

```mermaid
flowchart LR
    REFILL["refill<br/>N tokens per second"] -->|"until full"| B[("bucket<br/>capacity C")]
    B -->|"each request takes 1"| REQ["request allowed"]
    B -.->|"less than 1 token"| DENY["429 + Retry-After"]
```

- A new caller starts with a **full** bucket, so short bursts are fine.
- Tokens come back over time, at a steady rate.
- If the bucket has less than one token, the request is rejected and `Retry-After` says how long until the next token.

Refill is computed lazily: no timer runs. On each request the limiter adds `elapsed × rate` tokens, capped at capacity.

```go
b.tokens += elapsed * rate
if b.tokens > capacity { b.tokens = capacity }
if b.tokens >= 1 { b.tokens--; allow }
else { wait = (1 - b.tokens) / rate; deny }
```

## 5.2 User limiter

`middleware.NewRateLimiter(100, 10)` in `main.go`.

| Setting | Value |
|---|---|
| Capacity (burst) | 100 requests |
| Refill | 10 tokens / second (600 / minute sustained) |
| Key | `X-User-Id` set by JwtAuth |
| Idle bucket removed after | 10 minutes without requests |
| Cleanup runs at most | once per minute, during a request |

```mermaid
flowchart TD
    IN(["request"]) --> S{"public route<br/>or partner path?"}
    S -->|"yes"| NEXT0["next (no limit)"]
    S -->|"no"| U{"X-User-Id present<br/>and a number?"}
    U -->|"no"| E401["401 invalid_token"]
    U -->|"yes"| A["lock · cleanup idle buckets<br/>refill · take 1 token"]
    A --> OK{"token taken?"}
    OK -->|"yes"| NEXT["next"]
    OK -->|"no"| E429["429 rate_limit_exceeded<br/>Retry-After: ceil(wait), min 1"]
```

The `X-User-Id` check is a safety net. JwtAuth always sets it for these routes, so a 401 here would mean a wiring bug, not a client error.

### Why per user and not per IP

Students on campus Wi-Fi share one public IP behind NAT. Limiting per IP would make them throttle each other. The user id comes from a verified JWT, so it can't be faked to dodge the limit.

## 5.3 Partner limiter

`ratelimit.New(perMin, perMin, 0, nil)` in `main.go`, used inside PartnerAuth after the key is verified.

| Setting | Value |
|---|---|
| Rate | `PARTNER_RATE_LIMIT_PER_MIN` = 60 / minute (1 / second) |
| Burst | same as rate: 60 |
| Key | partner `KeyID` from the snapshot |
| Max tracked keys | 10 000 |
| Disabled when | rate ≤ 0 |

Limiting by **key id** (not by raw key or IP) means all of a partner's servers share one budget, and the limit is applied after the key is proven valid, so random invalid keys can't fill the bucket map.

### Memory protection

```mermaid
flowchart TD
    NEW{"new key and<br/>10 000 buckets already?"} -->|"no"| ADD["add bucket"]
    NEW -->|"yes"| SW{"swept in the<br/>last second?"}
    SW -->|"no"| SWEEP["sweep: delete every bucket<br/>that would be full again by now"]
    SW -->|"yes"| CHK
    SWEEP --> CHK{"still full?"}
    CHK -->|"yes"| EVICT["delete one arbitrary bucket"]
    CHK -->|"no"| ADD
    EVICT --> ADD
```

A bucket that has refilled to full carries no information (a new bucket would also start full), so deleting it is free.

Rejections are counted in `campus_gateway_partner_limiter_rejections_total{scope="key"}` and `campus_gateway_partner_auth_total{result="limited"}`.

## 5.4 The 429 responses

User limiter:

```http
HTTP/1.1 429 Too Many Requests
Retry-After: 1
Content-Type: application/problem+json

{
  "type": "https://api.user.ma/errors/rate-limit-exceeded",
  "title": "Too Many Requests",
  "status": 429,
  "code": "rate_limit_exceeded",
  "detail": "Too many requests. Please try again later.",
  "instance": "/api/v1/housing/rooms",
  "requestId": "..."
}
```

Partner limiter: same shape, `code: "rate_limited"`, `detail: "Too many requests for this partner API key."`.

## 5.5 Limits of this design

- **Per instance.** Buckets live in memory. With two gateway replicas, each user would get twice the budget. Scaling out would need a shared store (Redis).
- **Reset on restart.** A deploy gives everyone a full bucket again.
- **One global lock per limiter.** Fine at this scale; the critical section is a few arithmetic operations.
