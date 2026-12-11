# Campus++ API Gateway — Circuit Breaker Documentation

## 1. Introduction

The Circuit Breaker is a resilience mechanism implemented in the Campus++ API Gateway to protect backend services when they become unavailable or repeatedly fail.

Its main responsibility is to prevent the gateway from continuously forwarding requests to an unhealthy backend service.

Instead of repeatedly attempting operations that are likely to fail, the circuit breaker temporarily blocks requests to the affected upstream service.

The implementation uses three states:

- Closed
- Open
- Half-Open

Each state determines whether requests are allowed to reach the backend.

The implementation is located in:

```text
api-gateway/internal/proxy/
├── circuit_breaker.go
├── circuit_breaker_transport.go
├── proxy.go
└── error.go
```

## 2. Why Do We Need a Circuit Breaker?

In a microservices architecture, backend services communicate over a network.

A backend service can become unavailable for several reasons:

- Service crashes.
- Network connectivity problems.
- Database failures affecting the service.
- Resource exhaustion.
- Temporary service unavailability.
- Slow or unresponsive upstream services.

Without a circuit breaker, the gateway could continue forwarding requests to an unhealthy service.

For example:

```text
Client
  |
  v
API Gateway
  |
  v
Identity Service (Unavailable)
```

If the gateway continues sending requests to the unavailable service, those requests may repeatedly fail or wait for upstream timeouts.

This can consume resources and increase response times.

The circuit breaker helps prevent this situation by detecting repeated failures and temporarily stopping requests to the affected upstream.

Its objective is to:

- Reduce unnecessary upstream requests.
- Allow unhealthy services time to recover.
- Prevent repeated failures from affecting gateway resources.
- Detect when a backend becomes available again.
- Isolate failures between independent upstream services.

## 3. Circuit Breaker Architecture

The circuit breaker is integrated into the gateway's reverse proxy transport.

```text
                   Client
                      |
                      v
                    Nginx
                      |
                      v
                API Gateway
                      |
                  Middleware
                      |
                      v
                Reverse Proxy
                      |
                      v
             Circuit Breaker Transport
                      |
              +-------+-------+
              |               |
              v               v
          Identity         Housing
           Circuit          Circuit
              |               |
              v               v
          Identity         Housing
           Service          Service
```

Each upstream has its own circuit breaker.

This means an unhealthy Identity Service does not automatically open the circuit for Housing.

### Main components

| Component | Responsibility |
|---|---|
| `CircuitBreaker` | Maintains the state and controls request permissions |
| `CircuitPermit` | Represents permission for an operation and ensures its result is recorded safely |
| `CircuitBreakerTransport` | Connects circuit breaker decisions to HTTP requests |
| `NewProxy()` | Creates the transport and integrates it into the reverse proxy |
| `newErrorHandeler()` | Converts circuit-open and other proxy errors into HTTP responses |

## 4. Circuit Breaker States

The circuit breaker is a state machine.

It can operate in three different states.

### 4.1 Closed State

The Closed state represents normal operation.

Requests are allowed to reach the backend service.

The circuit breaker monitors the results of those requests.

```text
          CLOSED
             |
             v
       Request arrives
             |
             v
       Forward request
             |
       +-----+-----+
       |           |
       v           v
    Success      Failure
       |           |
       v           v
   Continue    Count failure
   normally        |
                   v
             Threshold reached?
```

In the Campus++ implementation, the failure threshold is five.

When the circuit breaker reaches this threshold, it transitions to Open.

### 4.2 Open State

The Open state means that the upstream service has experienced enough failures to trigger protection.

Requests are no longer forwarded to that upstream.

Instead, the circuit breaker rejects them immediately.

```text
             OPEN
               |
               v
        Request arrives
               |
               v
        Block request
               |
               v
       Return circuit error
```

The Open state lasts for 30 seconds in the current implementation.

This gives the backend service time to recover without receiving additional requests from the gateway.

### 4.3 Half-Open State

After the 30-second timeout expires, the circuit breaker allows a probe request.

This is the Half-Open state.

The purpose is to check whether the backend service has recovered.

Only one probe request is allowed at a time by the current implementation.

```text
           HALF-OPEN
                |
                v
        Allow probe request
                |
          +-----+-----+
          |           |
          v           v
       Success      Failure
          |           |
          v           v
        CLOSED       OPEN
```

If the probe succeeds, the circuit closes and normal traffic resumes.

If the probe fails, the circuit opens again for another recovery period.

## 5. State Transition Diagram

The complete state transition model is:

```text
                 5 failures
        +--------------------------+
        |                          |
        v                          |
     CLOSED --------------------> OPEN
        ^                           |
        |                           |
        | Successful probe          | 30 seconds elapsed
        |                           |
        +------------------------ HALF-OPEN
                                    |
                                    |
                              Probe fails
                                    |
                                    v
                                   OPEN
```

The transitions are:

| Current state | Condition | Next state |
|---|---|---|
| Closed | Five recorded failures | Open |
| Open | 30-second timeout expires | Half-Open |
| Half-Open | Probe succeeds | Closed |
| Half-Open | Probe fails | Open |

## 6. Circuit Breaker Configuration

File: `circuit_breaker.go`

The implementation defines:

```go
const (
    failureThreshold = 5
    openStateTimeout = 30 * time.Second
)
```

These constants control when the circuit opens and how long it remains open.

| Setting | Value | Purpose |
|---|---:|---|
| Failure threshold | 5 | Number of recorded failures required to open the circuit |
| Open timeout | 30 seconds | Time before a probe can be attempted |

### Example

Assume the Identity Service is unavailable.

```text
Request 1 -> Failure 1
Request 2 -> Failure 2
Request 3 -> Failure 3
Request 4 -> Failure 4
Request 5 -> Failure 5
```

After the fifth recorded failure, the circuit opens.

Subsequent requests are rejected without being forwarded to Identity.

After 30 seconds, the circuit allows a probe request to test the service.

## 7. Circuit Breaker Implementation

File: `circuit_breaker.go`

### 7.1 Circuit State

The implementation defines the states using a custom integer type.

```go
type CircuitState int

const (
    Closed CircuitState = iota
    Open
    HalfOpen
)
```

`CircuitState` represents the current state of the circuit breaker.

The constants represent:

- `Closed`: Normal request forwarding.
- `Open`: Requests are blocked.
- `HalfOpen`: A recovery probe is allowed.

The `iota` identifier automatically assigns successive integer values to these constants.

The implementation also provides a `String()` method to represent the states using readable names in logs.

### 7.2 CircuitBreaker Structure

The circuit breaker maintains its internal state in a structure:

```go
type CircuitBreaker struct {
    // Internal state and synchronization fields
}
```

Its implementation uses synchronization mechanisms to protect state transitions and coordinate concurrent requests.

The important responsibilities of this structure are:

- Maintaining the current circuit state.
- Tracking failures.
- Managing the open-state timeout.
- Controlling access to the Half-Open probe.
- Recording successful, failed, and neutral operations.

### 7.3 NewCircuitBreaker()

The constructor is:

```go
func NewCircuitBreaker() *CircuitBreaker
```

It creates a new circuit breaker in the initial Closed state.

A newly created circuit breaker is ready to allow requests.

### 7.4 Allow()

The method is:

```go
func (cb *CircuitBreaker) Allow() (*CircuitPermit, bool)
```

This method determines whether an operation can proceed.

It considers the current circuit state.

| State | Behavior |
|---|---|
| Closed | Allows the request |
| Open | Rejects the request until the timeout expires |
| Half-Open | Allows the single recovery probe |

The method returns two values:

- `*CircuitPermit`: Represents permission to execute and record the operation.
- `bool`: Indicates whether the operation is allowed.

The permit is important because the circuit breaker needs to know which operation is completing when its result is recorded.

### 7.5 CircuitPermit

The implementation uses a `CircuitPermit` to track an operation that has been allowed through the breaker.

This is particularly important for concurrent requests.

The permit uses atomic completion protection so that an operation cannot accidentally record its result more than once.

For example, an operation should not record both success and failure for the same permit.

### 7.6 RecordSuccess()

```go
func (cb *CircuitBreaker) RecordSuccess(
    permit *CircuitPermit,
)
```

This method records a successful operation.

A successful Half-Open probe allows the circuit breaker to transition back to Closed.

This indicates that the upstream service has recovered sufficiently to receive normal traffic.

### 7.7 RecordFailure()

```go
func (cb *CircuitBreaker) RecordFailure(
    permit *CircuitPermit,
)
```

This method records a failed operation.

Failures contribute to opening the circuit.

A failed Half-Open probe causes the circuit to return to Open.

### 7.8 RecordNeutral()

```go
func (cb *CircuitBreaker) RecordNeutral(
    permit *CircuitPermit,
)
```

Not every operation result should count as success or failure.

Some outcomes are neutral.

For example, a canceled request does not necessarily mean that the backend service is unhealthy.

The neutral operation releases the permit without treating the request as an upstream failure.

This is particularly important in Half-Open state, where the probe slot must be released if the operation does not produce a meaningful success or failure result.

### 7.9 State()

```go
func (cb *CircuitBreaker) State() CircuitState
```

Returns the current state of the circuit breaker.

This allows other components to inspect whether the circuit is Closed, Open, or Half-Open.

### 7.10 RetryAfter()

```go
func (cb *CircuitBreaker) RetryAfter() time.Duration
```

Returns the remaining time before the circuit breaker can allow another recovery attempt.

This information is used when the gateway reports that a circuit is open.

## 8. Circuit Breaker Transport

File: `circuit_breaker_transport.go`

The `CircuitBreakerTransport` integrates circuit breaker decisions with HTTP request forwarding.

It implements Go's `http.RoundTripper` interface.

```go
type CircuitBreakerTransport struct {
    next     http.RoundTripper
    breakers map[string]*CircuitBreaker
}
```

### 8.1 Why Do We Need CircuitBreakerTransport?

The `CircuitBreaker` controls whether an operation is allowed.

However, the gateway also needs a component that applies this decision to real HTTP requests.

That is the responsibility of `CircuitBreakerTransport`.

It sits between the reverse proxy and the underlying HTTP transport.

```text
Reverse Proxy
     |
     v
CircuitBreakerTransport
     |
     v
CircuitBreaker
     |
     +---- Allowed ----> Upstream HTTP Transport
     |
     +---- Rejected ---> CircuitOpenError
```

### 8.2 Upstream Identification

The implementation identifies an upstream using:

```go
func upstreamKey(target *url.URL) string {
    return target.Scheme + "://" + target.Host
}
```

For example:

```text
http://identity:8080
http://housing:8080
```

These produce separate upstream keys.

The circuit breaker map uses these keys to associate each upstream with its own breaker.

An important consequence is that two different routes pointing to the same scheme and host share the same circuit breaker.

For example, both the Identity API route and `/healthz` currently point to:

```text
http://identity:8080
```

Therefore, they share the Identity upstream's circuit breaker.

### 8.3 Creating the Transport

The constructor is:

```go
func NewCircuitBreakerTransport(
    next http.RoundTripper,
    routes []route,
) *CircuitBreakerTransport
```

It receives:

- The underlying HTTP transport.
- The configured internal routes.

It creates a circuit breaker for each distinct upstream.

This means the gateway maintains separate failure state for different upstream destinations.

### 8.4 RoundTrip()

The most important method is:

```go
func (cbt *CircuitBreakerTransport) RoundTrip(
    req *http.Request,
) (*http.Response, error)
```

The Go HTTP client and reverse proxy use `RoundTrip()` to execute an HTTP request.

The circuit breaker transport wraps this operation with protection.

Its high-level workflow is:

1. Identify the target upstream from the request URL.
2. Find the circuit breaker associated with that upstream.
3. Ask the breaker whether the request is allowed.
4. If blocked, return a `CircuitOpenError`.
5. If allowed, forward the request using the underlying transport.
6. Examine the result.
7. Record success, failure, or neutral outcome.
8. Return the response or error.

### 8.5 What Counts as an Upstream Failure?

The implementation uses:

```go
func isUpstreamFailure(statusCode int) bool {
    return statusCode == http.StatusInternalServerError ||
        statusCode == http.StatusServiceUnavailable
}
```

The circuit breaker treats HTTP 500 and HTTP 503 as upstream failures.

The classification is:

| Result | Classification |
|---|---|
| Transport error | Failure |
| HTTP 500 | Failure |
| HTTP 503 | Failure |
| HTTP 2xx | Success |
| HTTP 3xx | Success |
| Other HTTP status codes | Neutral |
| Context canceled | Neutral |
| Context deadline exceeded | Neutral |

This distinction is important.

For example, an HTTP 400 response normally means the client sent an invalid request. It does not necessarily mean that the backend service is unhealthy.

Therefore, the circuit breaker does not count every non-2xx response as a failure.

Similarly, a canceled client request does not necessarily indicate an upstream service failure.

## 9. Integration with the Reverse Proxy

File: `proxy.go`

The circuit breaker transport is initialized inside `NewProxy()`.

The relevant code is:

```go
upstreamTransport := NewUpstreamTransport()

circuitBreakerTransport := NewCircuitBreakerTransport(
    upstreamTransport,
    routes,
)
```

First, the gateway creates the normal upstream HTTP transport.

Then it wraps that transport with the circuit breaker.

Finally, the reverse proxy uses the circuit breaker transport:

```go
return &httputil.ReverseProxy{
    Director:     newDirector(routes),
    Transport:    circuitBreakerTransport,
    ErrorHandler: newErrorHandeler(),
}, nil
```

The complete request path is:

```text
Incoming Request
       |
       v
Reverse Proxy
       |
       v
Director
       |
       v
CircuitBreakerTransport
       |
       v
CircuitBreaker
       |
       +------ Open ------> Reject Request
       |
       +------ Allowed ---> Upstream HTTP Transport
                                  |
                                  v
                            Backend Service
```

The circuit breaker does not replace the HTTP transport.

It wraps the transport to decide whether an upstream request should be executed.

## 10. Circuit Breaker Error Handling

File: `error.go`

When the circuit breaker blocks a request, it returns a specific error.

The implementation defines:

```go
var ErrCircuitOpen = errors.New(
    "circuit breaker is open",
)
```

It also defines:

```go
type CircuitOpenError struct {
    Upstream   string
    RetryAfter time.Duration
}
```

This error contains information about:

- The upstream that is currently blocked.
- How long the client should wait before retrying.

The reverse proxy's centralized error handler recognizes this error and generates an HTTP response.

### Circuit Open Response

The gateway returns:

```http
HTTP/1.1 503 Service Unavailable
Content-Type: application/problem+json
Retry-After: ...
X-Request-Id: ...
```

The Problem Details error code is:

```json
{
  "code": "circuit_breaker_open"
}
```

### Why HTTP 503?

HTTP 503 Service Unavailable indicates that the gateway cannot currently serve the request because the required upstream is temporarily unavailable.

The `Retry-After` header provides the remaining recovery delay.

The gateway does not forward the blocked request to the backend.

## 11. Circuit Breaker Example

Assume the Identity Service becomes unavailable.

The gateway receives requests for the Identity Service.

### Phase 1: Normal Operation

The circuit is Closed.

Requests are forwarded to Identity.

```text
Request 1 -> Identity -> Success
Request 2 -> Identity -> Success
Request 3 -> Identity -> Success

Circuit: CLOSED
```

### Phase 2: Backend Failures

Identity begins returning HTTP 503.

```text
Request 1 -> HTTP 503 -> Failure 1
Request 2 -> HTTP 503 -> Failure 2
Request 3 -> HTTP 503 -> Failure 3
Request 4 -> HTTP 503 -> Failure 4
Request 5 -> HTTP 503 -> Failure 5
```

The circuit reaches its failure threshold.

```text
Circuit: CLOSED -> OPEN
```

### Phase 3: Requests Are Blocked

The gateway receives another Identity request.

```text
Client
  |
  v
API Gateway
  |
  v
Circuit Breaker
  |
  v
Circuit is OPEN
  |
  v
HTTP 503 Service Unavailable
```

The request is rejected without contacting Identity.

### Phase 4: Recovery Attempt

After 30 seconds, the circuit allows a probe request.

```text
Circuit: OPEN -> HALF-OPEN
```

The probe is forwarded to Identity.

### Phase 5: Backend Recovers

If Identity responds successfully:

```text
Probe -> Identity -> HTTP 200
```

The circuit closes.

```text
Circuit: HALF-OPEN -> CLOSED
```

Normal traffic can resume.

### Alternative: Backend Still Fails

If Identity still returns HTTP 503:

```text
Probe -> Identity -> HTTP 503
```

The circuit opens again.

```text
Circuit: HALF-OPEN -> OPEN
```

The gateway waits another recovery period before allowing a new probe.

## 12. Concurrency and Thread Safety

The gateway processes requests concurrently.

Multiple requests can reach the same circuit breaker at nearly the same time.

Without synchronization, concurrent requests could modify circuit state incorrectly.

The implementation uses synchronization mechanisms in `CircuitBreaker`, including:

- `sync.Mutex`
- Atomic permit completion protection

These mechanisms protect circuit state transitions and ensure that a permit is completed only once.

### Why Is the Half-Open Probe Restricted?

When a service has just recovered, it may not be ready to handle a large number of simultaneous requests.

Allowing only one probe at a time helps prevent a recovering service from being overwhelmed.

For example:

```text
                  HALF-OPEN
                      |
             +--------+--------+
             |        |        |
             v        v        v
          Request A Request B Request C
             |        |        |
             v        X        X
           Allowed  Rejected Rejected
```

Only one request is allowed to test the backend during this recovery phase.

## 13. Circuit Breaker vs Rate Limiter

Although both mechanisms reject requests, they solve different problems.

| Feature | Rate Limiter | Circuit Breaker |
|---|---|---|
| Main purpose | Control incoming request volume | Protect unhealthy upstream services |
| Protection target | Campus traffic allowance | Backend service availability |
| Mechanism | Token Bucket | State machine |
| Identity | Campus ID | Upstream scheme and host |
| Rejection status | 429 Too Many Requests | 503 Service Unavailable |
| Recovery | Token replenishment | Upstream recovery probe |

The rate limiter protects backend services from excessive traffic.

The circuit breaker protects the gateway and backend services from repeated failures.

They complement each other.

## 14. Circuit Breaker vs Retry

A circuit breaker and retry mechanism are not the same.

**Retry** means attempting an operation again after a failure.

**Circuit breaker** means temporarily preventing operations when failures become persistent.

For example:

```text
Retry:
Request -> Failure -> Try again

Circuit Breaker:
Request -> Failure
Request -> Failure
Request -> Failure
Threshold reached
Circuit opens
Further requests are blocked
```

The current Campus++ implementation uses a circuit breaker but does not demonstrate a retry mechanism in the supplied transport code.

## 15. Important Design Considerations

### Per-upstream isolation

Each distinct upstream scheme and host has its own circuit breaker.

An unhealthy Identity Service does not automatically block requests to Housing.

### Failure classification

Only transport errors and HTTP 500/503 responses count as failures in the supplied implementation.

Other HTTP responses and canceled or deadline-exceeded requests are neutral.

### Recovery protection

The Half-Open state allows a single probe rather than immediately restoring unrestricted traffic.

### Fail-fast behavior

When a circuit is Open, the gateway rejects requests without attempting another upstream call.

### Timeout configuration

The circuit remains Open for 30 seconds before a recovery probe is allowed.

### Error visibility

The gateway returns HTTP 503 with a Problem Details response and `Retry-After` information when a circuit is open.

## 16. Summary

The Campus++ API Gateway uses a Circuit Breaker pattern to protect backend services from repeated upstream failures.

Its main characteristics are:

- Separate circuit breaker for each distinct upstream.
- Three states: Closed, Open, and Half-Open.
- Five recorded failures required to open the circuit.
- Thirty-second Open state timeout.
- One recovery probe at a time.
- Failure classification based on transport errors and HTTP 500/503 responses.
- Neutral handling for canceled requests and other non-failure HTTP statuses.
- Atomic permit completion and synchronization for concurrent requests.
- HTTP 503 responses with `Retry-After` when the circuit is open.

The result is a gateway that can isolate unhealthy backend services, reject requests quickly when an upstream is failing, and cautiously test service recovery before restoring normal traffic.