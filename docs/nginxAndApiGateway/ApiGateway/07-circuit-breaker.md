# 7. Circuit breaker

When a service is failing, sending it more traffic only makes things worse: requests pile up, threads and connections are held, and users wait for timeouts. The circuit breaker **stops sending traffic to a failing upstream for a while**, answers immediately with `503`, then carefully tests whether the upstream has recovered.

Files: `internal/proxy/circuit_breaker.go` (the state machine) and `internal/proxy/circuit_breaker_Transport.go` (the `http.RoundTripper` that uses it).

## 7.1 One breaker per upstream

At startup, `NewCircuitBreakerTransport` creates one breaker per distinct `scheme://host` in the route table:

```mermaid
flowchart LR
    R1["route identity"] --> K1["http://identity:8080"]
    R2["route health"] --> K1
    R3["route partner"] --> K1
    R4["route housing"] --> K2["http://housing:8080"]
    R5["route partner-shifts"] --> K2
    K1 --> B1[("breaker #1")]
    K2 --> B2[("breaker #2")]
```

Three routes share identity's breaker, two share housing's. If housing breaks, identity traffic is unaffected.

## 7.2 States

```mermaid
stateDiagram-v2
    [*] --> Closed

    Closed --> Closed: success → failureCount = 0
    Closed --> Closed: failure, failureCount < 5
    Closed --> Open: 5th consecutive failure

    Open --> Open: request within 30 s of last failure → rejected (503)
    Open --> HalfOpen: first request after 30 s → becomes the probe

    HalfOpen --> HalfOpen: other requests while probe in flight → rejected (503)
    HalfOpen --> Closed: probe succeeds
    HalfOpen --> Open: probe fails → 30 s timer restarts
    HalfOpen --> HalfOpen: probe neutral → slot freed, next request probes
```

| State | Requests | Leaves when |
|---|---|---|
| **Closed** | All pass | 5 failures in a row → Open |
| **Open** | All rejected with 503 + `Retry-After` | 30 s since the last failure → HalfOpen |
| **HalfOpen** | Exactly **one** probe passes, the rest are rejected | probe success → Closed; probe failure → Open |

| Constant | Value |
|---|---|
| `failureThreshold` | 5 |
| `openStateTimeout` | 30 s |

"Consecutive" because any success in Closed resets `failureCount` to 0.

## 7.3 What counts as a failure

`RoundTrip` classifies every attempt:

```mermaid
flowchart TD
    A["breaker.Allow()"] -->|"denied"| X["return CircuitOpenError → 503"]
    A -->|"permit"| RT["next.RoundTrip(req)"]
    RT --> E{"error?"}
    E -->|"yes, ctx canceled<br/>or deadline exceeded"| N1["RecordNeutral<br/>the client left, not the upstream's fault"]
    E -->|"yes, other<br/>(refused, DNS, timeout)"| F1["RecordFailure"]
    E -->|"no"| S{"status"}
    S -->|"500 or 503"| F2["RecordFailure"]
    S -->|"200–399"| OK["RecordSuccess"]
    S -->|"anything else<br/>4xx, 501, 502, 504..."| N2["RecordNeutral"]
```

| Result | Recorded as | Why |
|---|---|---|
| Connection refused, DNS error, response-header timeout | **failure** | Upstream is unreachable or stuck |
| `500 Internal Server Error` | **failure** | Upstream is broken |
| `503 Service Unavailable` | **failure** | Upstream says it's overloaded |
| `2xx`, `3xx` | **success** | Healthy |
| `4xx` | neutral | Client's mistake (bad input, not found, forbidden) |
| `502`, `504`, other 5xx | neutral | Not counted by `isUpstreamFailure` |
| Client canceled / context deadline | neutral | Not the upstream's fault |

A neutral result changes nothing in Closed, and in HalfOpen it releases the probe slot so the next request can probe.

## 7.4 Permits and generations

Requests take time. By the time a slow request finishes, the breaker may have changed state. Without care, an old result could close or open the breaker wrongly. The code prevents that with **permits**:

```go
type CircuitPermit struct {
    generation uint64      // breaker generation when the permit was issued
    probe      bool        // true if this request is the half-open probe
    completed  atomic.Bool // ensures the result is recorded only once
}
```

- Every state change increments `cb.generation`.
- `Allow()` returns a permit stamped with the current generation.
- `Record*` ignores the result if `permit.generation != cb.generation`.
- `completed.CompareAndSwap(false, true)` makes a second `Record*` on the same permit a no-op.

```mermaid
sequenceDiagram
    participant A as Slow request A
    participant CB as Breaker
    participant B as Requests B..F
    A->>CB: Allow() → permit gen 0
    B->>CB: 5 failures (gen 0)
    Note over CB: Open, generation = 1
    A->>CB: RecordSuccess(gen 0)
    Note over CB: ignored: stale generation<br/>breaker stays Open ✓
```

Without generations, A's late success would reset the failure count of an already-open breaker.

## 7.5 Half-open probe in detail

```mermaid
sequenceDiagram
    participant C1 as Client 1
    participant C2 as Client 2
    participant CB as Breaker
    participant U as housing

    Note over CB: Open, 30 s passed
    C1->>CB: Allow()
    CB-->>C1: probe permit (state → HalfOpen)
    C2->>CB: Allow()
    CB-->>C2: denied → 503
    C1->>U: GET /housing/rooms
    alt housing recovered
        U-->>C1: 200
        C1->>CB: RecordSuccess(probe)
        Note over CB: Closed, count = 0
    else still failing
        U-->>C1: 500
        C1->>CB: RecordFailure(probe)
        Note over CB: Open again, timer restarts
    end
```

Only one request tests the upstream. If it's still down, one user gets the failure instead of everyone.

## 7.6 Retry-After

`RetryAfter()` tells clients when to try again:

| State | Value |
|---|---|
| Open | remaining time of the 30 s window, at least 1 s |
| HalfOpen | 1 s |
| Closed | 0 |

The ErrorHandler rounds it up to whole seconds and sends it as the `Retry-After` header.

## 7.7 The 503 response

```http
HTTP/1.1 503 Service Unavailable
Retry-After: 23
Content-Type: application/problem+json
X-Request-Id: 6f1c...

{
  "type": "about:blank",
  "title": "Service Unavailable",
  "status": 503,
  "code": "circuit_breaker_open",
  "detail": "The upstream service is temporarily unavailable. Please retry later.",
  "instance": "/housing/rooms",
  "requestId": "6f1c..."
}
```

`instance` shows the rewritten path, because the Director has already run.

## 7.8 A full outage, end to end

```mermaid
sequenceDiagram
    participant C as Clients
    participant G as Gateway
    participant H as housing

    Note over G,H: Phase 1 · healthy (Closed)
    C->>G: requests
    G->>H: forwarded
    H-->>G: 200
    G-->>C: 200

    Note over G,H: Phase 2 · housing breaks
    loop 5 times
        C->>G: request
        G->>H: forwarded
        H-->>G: 500
        G-->>C: 500
    end
    Note over G: Open

    Note over G,H: Phase 3 · protected (Open, 30 s)
    C->>G: request
    G-->>C: 503 circuit_breaker_open (no call to housing)

    Note over G,H: Phase 4 · probe (HalfOpen)
    C->>G: request
    G->>H: probe
    H-->>G: 200
    G-->>C: 200
    Note over G: Closed, back to normal
```

## 7.9 Logs

Every state change is logged with `slog`:

| Event | Level |
|---|---|
| Breaker created at startup | INFO |
| Request blocked (Open) | WARN, with `retry_after` |
| Failure recorded | WARN |
| State changed to Open | ERROR |
| State changed to Closed | INFO |
| Neutral result / canceled request | DEBUG |

There's no Prometheus metric for breaker state yet. An open breaker is visible only as 503s in `campus_gateway_http_requests_total`.
