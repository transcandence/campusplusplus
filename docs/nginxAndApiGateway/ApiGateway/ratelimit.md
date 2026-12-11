# Campus++ API Gateway — Rate Limiter Documentation

## 1. Introduction

The Rate Limiter is a middleware component responsible for controlling the number of requests that clients can send through the Campus++ API Gateway.

Its primary purpose is to protect backend services from excessive traffic and prevent a single campus from consuming an unreasonable amount of API resources.

The implementation uses the **Token Bucket algorithm**, with a separate bucket for each campus.

The rate limiter is implemented in:

`api-gateway/internal/middleware/ratelimit.go`

It is initialized in:

`api-gateway/cmd/server/main.go`

```go
rateLimiter := middleware.NewRateLimiter(100, 10)
rateLimitedProxy := rateLimiter.Middleware(gatewayProxy)
```

This configures a bucket capacity of 100 tokens and a refill rate of 10 tokens per second.

## 2. Why Do We Need Rate Limiting?

Without rate limiting, clients could continuously send requests to the API Gateway.

This can cause several problems:

- Excessive traffic reaching backend services.
- Increased CPU and memory consumption.
- Backend service overload.
- Degraded response times for other users.
- Increased risk of denial-of-service conditions.

Rate limiting introduces a controlled request allowance.

Instead of allowing unlimited requests, the gateway checks whether the campus associated with a request has sufficient capacity before forwarding it.

## 3. Architecture and Integration

The rate limiter is part of the API Gateway middleware chain.

```text
                   Client
                      |
                      v
                    Nginx
                      |
                      v
                API Gateway
                      |
                      v
                 Metrics
                      |
                      v
                JWT Auth
                      |
              +-------+-------+
              |               |
          Public Route    Protected Route
              |               |
              |               v
              |          Rate Limiter
              |               |
              |        +------+------+
              |        |             |
              |      Allowed      Rejected
              |        |             |
              |        v             v
              |   Reverse Proxy   HTTP 429
              |        |
              +--------+
                       |
                       v
                 Backend Services
```

The actual middleware composition is:

```go
rateLimiter := middleware.NewRateLimiter(100, 10)
rateLimitedProxy := rateLimiter.Middleware(gatewayProxy)
protectedProxy := middleware.JwtAuth(publicKey, rateLimitedProxy)
metricsProxy := middleware.Metrics(protectedProxy)
```

The execution order is:

1. Metrics
2. JWT Authentication
3. Rate Limiting
4. Reverse Proxy

### Why does JWT authentication execute before rate limiting?

The rate limiter identifies the bucket using the authenticated campus ID.

That ID is provided by the JWT authentication middleware through:

```http
X-Campus-Id
```

The authentication middleware verifies the JWT and injects this trusted header.

The rate limiter can therefore identify the campus without trusting a campus ID supplied directly by the client.

This is why authentication must execute before rate limiting.

## 4. Token Bucket Algorithm

The Token Bucket algorithm is a rate-limiting mechanism that controls request consumption using a bucket containing tokens.

Each request consumes one token.

Tokens are replenished over time at a configured rate.

The bucket has a maximum capacity, meaning it cannot accumulate unlimited tokens.

### 4.1 How It Works

The algorithm has three important concepts:

| Concept | Meaning |
|---|---|
| Capacity | Maximum number of tokens the bucket can hold |
| Refill rate | Number of tokens added per second |
| Token consumption | Number of tokens required by each request |

The Campus++ configuration is:

| Parameter | Value |
|---|---:|
| Capacity | 100 tokens |
| Refill rate | 10 tokens/second |
| Request cost | 1 token |

### 4.2 Initial Bucket

When a campus receives its first rate-limited request, its bucket starts with the configured capacity.

For example:

```text
Campus A

Bucket capacity: 100
Available tokens: 100
Refill rate: 10 tokens/second
```

The first request consumes one token.

```text
Before request: 100 tokens
Request cost:     1 token
After request:   99 tokens
```

### 4.3 Token Refill

Tokens are replenished according to the time elapsed since the previous refill calculation.

Conceptually, the implementation uses:

```go
elapsed := now.Sub(b.lastRefill).Seconds()
b.tokens += elapsed * rl.refillRate
```

Where:

- `now` is the current time.
- `b.lastRefill` is the previous refill timestamp.
- `elapsed` is the time difference in seconds.
- `rl.refillRate` is the number of tokens replenished per second.

The bucket cannot exceed its maximum capacity.

For example, assume the bucket contains 50 tokens and 3 seconds have elapsed.

```text
Current tokens: 50
Elapsed time:    3 seconds
Refill rate:    10 tokens/second

New tokens = 50 + (3 × 10)

New tokens = 80
```

The bucket now contains 80 tokens.

### 4.4 Request Consumption

Every accepted request consumes one token.

For example:

```text
Available tokens: 80

Request 1 -> 79
Request 2 -> 78
Request 3 -> 77
```

When the bucket has fewer than one token, the request is rejected.

The rate limiter does not forward rejected requests to the backend service.

### 4.5 Burst Traffic

One advantage of the Token Bucket algorithm is that it allows temporary bursts of requests.

For example, a campus with a full bucket can make up to 100 requests without waiting for additional tokens to refill.

After consuming all 100 tokens, it must wait for tokens to become available again.

At a refill rate of 10 tokens per second, a completely empty bucket replenishes approximately 10 tokens every second.

This provides flexibility for normal traffic bursts while maintaining a controlled long-term request rate.

## 5. Per-Campus Rate Limiting

The Campus++ rate limiter does not maintain one global bucket for all requests.

Instead, it maintains a separate bucket for each campus.

The internal data structure is:

```go
type RateLimiter struct {
    mu          sync.Mutex
    buckets     map[string]*bucket
    capacity    float64
    refillRate  float64
    lastCleanup time.Time
}
```

The `buckets` map stores the rate-limiting state for each campus.

The campus ID is used as the map key.

For example:

```text
buckets
   |
   +-- "101" -> Campus 101 bucket
   |
   +-- "102" -> Campus 102 bucket
   |
   +-- "103" -> Campus 103 bucket
```

Each campus has its own token balance.

### Example

Assume three campuses are sending requests.

| Campus | Initial tokens | Requests consumed | Remaining tokens |
|---|---:|---:|---:|
| Campus 101 | 100 | 60 | 40 |
| Campus 102 | 100 | 20 | 80 |
| Campus 103 | 100 | 100 | 0 |

Campus 101 consuming tokens does not reduce the token balance of Campus 102 or Campus 103.

This provides isolation between campuses.

One campus exhausting its allowance does not automatically prevent other campuses from making requests.

## 6. Internal Data Structures

The implementation uses a `bucket` structure to track the state of each campus.

```go
type bucket struct {
    tokens     float64
    lastRefill time.Time
    lastSeen   time.Time
}
```

Each field has a specific responsibility.

| Field | Responsibility |
|---|---|
| `tokens` | Current available token balance |
| `lastRefill` | Timestamp used to calculate token replenishment |
| `lastSeen` | Timestamp of the most recent bucket activity |

The use of `float64` for tokens allows fractional token replenishment.

For example, after 50 milliseconds at a refill rate of 10 tokens per second:

```text
0.05 × 10 = 0.5 tokens
```

The bucket can therefore accumulate fractional tokens over time.

The `lastSeen` field is used to identify inactive buckets for cleanup.

## 7. Rate Limiter Initialization

The constructor is:

```go
func NewRateLimiter(capacity int, refillRate float64) *RateLimiter
```

It receives two configuration parameters:

- `capacity`: Maximum number of tokens allowed in a bucket.
- `refillRate`: Number of tokens replenished per second.

The constructor initializes the internal map and stores these settings.

The gateway creates the limiter using:

```go
middleware.NewRateLimiter(100, 10)
```

This means every newly initialized campus bucket has a capacity of 100 tokens and replenishes at 10 tokens per second.

## 8. Request Authorization and Rate-Limit Processing

The rate limiter is implemented as HTTP middleware.

Its middleware method is:

```go
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler
```

It receives the next HTTP handler, which in this case is the reverse proxy.

For every incoming request, the middleware performs the following operations:

1. Checks whether the request is a public route.
2. If public, forwards it without consuming a rate-limit token.
3. For protected requests, retrieves the authenticated campus ID from `X-Campus-Id`.
4. Validates that the campus ID is present and usable.
5. Checks the campus bucket.
6. Consumes one token if available.
7. Forwards the request to the reverse proxy if allowed.
8. Returns an error response if the bucket has insufficient tokens.

### Why are public routes skipped?

Authentication endpoints such as login and registration must be accessible without an existing access token.

The rate limiter skips routes recognized by `isPublicRoute()`.

This keeps the public-route policy consistent with the JWT authentication middleware.

### Why is the campus ID required?

The rate limiter uses campus ID as the identity of the bucket.

If the campus ID is missing or invalid, the gateway cannot safely determine which bucket should be charged.

The middleware therefore returns an HTTP 401 response instead of forwarding the request.

## 9. Concurrency Protection

The gateway can receive many HTTP requests simultaneously.

Multiple requests may attempt to access or modify the same campus bucket at the same time.

Without synchronization, concurrent operations could cause race conditions or incorrect token balances.

The implementation uses:

```go
mu sync.Mutex
```

A mutex provides exclusive access to shared bucket data while the rate limiter performs its operations.

Conceptually:

```text
Request A ----+
              |
Request B ----+----> Mutex ----> Bucket update
              |
Request C ----+
```

Only one operation can hold the mutex at a time.

This protects:

- Bucket creation.
- Token replenishment.
- Token consumption.
- Last activity timestamps.
- Inactive bucket cleanup.

The mutex is particularly important because the bucket map is shared between concurrent HTTP requests.

## 10. Inactive Bucket Cleanup

The rate limiter maintains a bucket for every campus that uses it.

Without cleanup, the map could continue growing as new campuses make requests.

To prevent unnecessary memory usage, the implementation removes inactive buckets.

The configuration includes:

```go
const (
    bucketIdTimeout = 10 * time.Minute
    cleanupInterval = 1 * time.Minute
)
```

### Bucket expiration

A bucket is considered inactive when it has not been used for more than 10 minutes.

The `lastSeen` timestamp identifies when the bucket was last active.

### Cleanup interval

The cleanup operation is attempted at one-minute intervals.

The method responsible for removing inactive buckets is:

```go
func (rl *RateLimiter) cleanupInactive(now time.Time)
```

It examines the stored buckets and removes those that have exceeded the inactivity timeout.

### Why do we need both values?

They have different purposes:

| Setting | Purpose |
|---|---|
| 10-minute timeout | Determines when a bucket is considered inactive |
| 1-minute interval | Determines how frequently cleanup is attempted |

For example:

```text
10:00 -> Campus 101 last request
10:05 -> Campus 101 remains inactive
10:10 -> Bucket reaches inactivity threshold
11:00 -> Next cleanup opportunity, if applicable
```

The actual removal occurs when the cleanup method runs and identifies the expired bucket.

After removal, a future request from that campus creates a new bucket.

## 11. Handling Rate-Limit Rejections

When a campus has insufficient tokens, the gateway rejects the request.

The function responsible for this response is:

```go
func writeProblem429(
    w http.ResponseWriter,
    r *http.Request,
    retryAfter time.Duration,
)
```

The response uses:

```http
HTTP/1.1 429 Too Many Requests
Content-Type: application/problem+json
Retry-After: ...
X-Request-Id: ...
```

The error code is:

```json
{
  "code": "rate_limit_exceeded"
}
```

The response also contains Problem Details fields describing the error.

### What is Retry-After?

`Retry-After` tells the client how long it should wait before retrying.

For example:

```http
HTTP/1.1 429 Too Many Requests
Retry-After: 2
```

This indicates that the client should wait approximately two seconds before retrying.

The value is calculated from the time required for the bucket to replenish enough tokens to accept another request.

It is not a guarantee that the next request will succeed if other requests consume the available tokens first.

## 12. Important Configuration Constants

The implementation defines the following constants:

| Constant | Value | Purpose |
|---|---:|---|
| `defaultCapacity` | 100 | Default bucket capacity |
| `defaultRefillRate` | 10.0 | Default refill rate |
| `bucketIdTimeout` | 10 minutes | Bucket inactivity threshold |
| `cleanupInterval` | 1 minute | Cleanup frequency |

The gateway explicitly initializes the rate limiter with `100` and `10`, so those are the active values supplied by `main.go`.

## 13. Error Response Summary

| Situation | HTTP status | Result |
|---|---:|---|
| Public route | Continues normally | No token consumed |
| Valid campus ID and available token | Continues normally | One token consumed |
| Missing or invalid campus ID | 401 Unauthorized | Request rejected |
| No available token | 429 Too Many Requests | Request rejected |
| Sufficient tokens after refill | Continues normally | One token consumed |

## 14. Important Design Considerations

### Campus-level isolation

Each campus has its own bucket. Traffic from one campus does not consume another campus's tokens.

### Authentication dependency

The rate limiter depends on JWT authentication to provide a trusted campus ID.

### Memory management

Inactive buckets are removed to prevent unnecessary growth of the internal map.

### Concurrent request safety

A mutex protects shared state from concurrent modifications.

### Burst handling

The Token Bucket algorithm permits temporary traffic bursts while controlling sustained request volume.

### Public endpoint behavior

Public endpoints bypass the rate limiter in the current implementation. This means the rate limiter does not provide traffic protection for those endpoints.

## 15. Summary

The Campus++ API Gateway Rate Limiter uses a per-campus Token Bucket algorithm to control incoming protected API requests.

Its main characteristics are:

- 100-token bucket capacity.
- 10-token-per-second refill rate.
- One token consumed per accepted protected request.
- Separate bucket for each campus.
- JWT-based campus identification.
- Mutex-based concurrency protection.
- Automatic removal of inactive buckets.
- Standardized HTTP 401 and 429 error responses.
- Dynamic `Retry-After` information.

The result is a rate-limiting mechanism that provides campus-level traffic isolation and helps protect backend services from excessive request volume.