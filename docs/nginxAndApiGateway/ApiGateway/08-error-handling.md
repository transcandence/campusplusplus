# 8. Error handling

Every error the gateway produces itself has the same format: **RFC 7807 Problem Details**, served as `application/problem+json`. Clients and the frontend can parse every gateway error the same way.

Errors returned **by the services** (a 400 from identity, a 404 from housing) pass through untouched. The services use the same format.

## 8.1 The problem package

`internal/problem/problem.go`:

```go
type Details struct {
    Type      string `json:"type"`
    Title     string `json:"title"`
    Status    int    `json:"status"`
    Code      string `json:"code"`
    Detail    string `json:"detail"`
    Instance  string `json:"instance,omitempty"`
    RequestID string `json:"requestId"`
}
```

`problem.Write` fills the blanks, sets headers and writes the body:

```mermaid
flowchart LR
    D["Details"] --> T{"Type empty?"}
    T -->|"yes"| T1["about:blank"]
    T --> TI{"Title empty?"}
    TI -->|"yes"| TI1["http.StatusText(status)"]
    TI --> I{"Instance empty?"}
    I -->|"yes"| I1["request path"]
    I --> R{"RequestID empty?"}
    R -->|"yes"| R1["X-Request-Id if it's a valid UUID,<br/>else a new UUID"]
    R --> H["Content-Type: application/problem+json<br/>X-Request-Id: id<br/>WriteHeader(status)<br/>JSON body"]
```

`problem.Respond(w, r, status, code, detail)` is a shortcut for the common case.

### Example

```json
{
  "type": "about:blank",
  "title": "Unauthorized",
  "status": 401,
  "code": "missing_api_key",
  "detail": "Missing X-API-Key header.",
  "instance": "/api/v1/partner/companies",
  "requestId": "3d1f6a2e-6c0e-4b3a-9d55-0f7c1a2b9e10"
}
```

| Field | Meaning |
|---|---|
| `type` | URI identifying the error kind (`about:blank` = "see status") |
| `title` | Short standard text for the status |
| `status` | HTTP status, repeated in the body |
| `code` | **Stable machine-readable code**. Clients should branch on this |
| `detail` | Human-readable explanation |
| `instance` | Path that failed |
| `requestId` | Same as the `X-Request-Id` header; quote it when reporting a bug |

## 8.2 Every gateway error

```mermaid
flowchart TD
    subgraph PA["PartnerAuth"]
        A1["401 missing_api_key"]
        A2["401 invalid_api_key"]
        A3["503 upstream_unavailable"]
        A4["429 rate_limited"]
    end
    subgraph JA["JwtAuth"]
        B1["404 not_found (internal path)"]
        B2["401 invalid_token"]
    end
    subgraph RL["RateLimiter"]
        C1["401 invalid_token"]
        C2["429 rate_limit_exceeded"]
    end
    subgraph EH["Proxy ErrorHandler"]
        D1["503 circuit_breaker_open"]
        D2["404 not_found (no route)"]
        D3["502 bad_gateway"]
    end
```

| Status | `code` | Raised by | Extra headers | When |
|---|---|---|---|---|
| 401 | `missing_api_key` | PartnerAuth | `WWW-Authenticate: ApiKey realm="campus-partner"` | No `X-API-Key` on a partner path |
| 401 | `invalid_api_key` | PartnerAuth | `WWW-Authenticate: ApiKey ...` | Key too long, or not in the snapshot |
| 503 | `upstream_unavailable` | PartnerAuth | | Keyset not loaded yet |
| 503 | `upstream_unavailable` | PartnerAuth | `Retry-After: 5` | Keyset older than 5 min |
| 429 | `rate_limited` | PartnerAuth | `Retry-After` | Partner key over its limit |
| 404 | `not_found` | JwtAuth | | `/api/v1/{identity,housing}/internal/*` |
| 401 | `invalid_token` | JwtAuth | `WWW-Authenticate: Bearer realm="campus-api"` | Missing / malformed header, or bad token |
| 401 | `invalid_token` | RateLimiter | `WWW-Authenticate: Bearer ...` | `X-User-Id` missing or not numeric |
| 429 | `rate_limit_exceeded` | RateLimiter | `Retry-After` | User bucket empty |
| 503 | `circuit_breaker_open` | ErrorHandler | `Retry-After` | Breaker open or probe in flight |
| 404 | `not_found` | ErrorHandler | | No route matched |
| 502 | `bad_gateway` | ErrorHandler | | Upstream unreachable or timed out |

## 8.3 The proxy ErrorHandler

`internal/proxy/error.go` runs whenever the transport returns an error instead of a response:

```mermaid
flowchart TD
    E(["transport error"]) --> C{"errors.As(err, *CircuitOpenError)?"}
    C -->|"yes"| R503["503 circuit_breaker_open<br/>Retry-After = ceil(RetryAfter), min 1"]
    C -->|"no"| H{"r.URL.Host empty?<br/>(Director found no route)"}
    H -->|"yes"| R404["404 not_found<br/>type: RFC 9110 §15.5.5"]
    H -->|"no"| R502["502 bad_gateway<br/>Upstream service is unreachable"]
```

Why "no route" shows up here: when the Director finds no match, it clears `URL.Host`. The transport can't send a request without a host, returns an error, and the ErrorHandler recognizes the empty host as "no route".

### 502 vs 503

| | 502 Bad Gateway | 503 Service Unavailable |
|---|---|---|
| Meaning | "I tried, the upstream didn't answer properly" | "I didn't even try, the upstream is known to be down" |
| Cost | Waited up to 3 s (dial) or 5 s (headers) | Immediate |
| Retry hint | none | `Retry-After` |

## 8.4 WWW-Authenticate

401 responses tell the client **how** to authenticate:

| Route type | Header |
|---|---|
| User routes | `WWW-Authenticate: Bearer realm="campus-api"` |
| Partner routes | `WWW-Authenticate: ApiKey realm="campus-partner"` |

This is required by RFC 9110 for 401 responses.

## 8.5 Request id and errors

```mermaid
sequenceDiagram
    participant N as nginx
    participant G as Gateway
    participant S as Service
    N->>G: X-Request-Id: abc (from $request_id)
    alt error inside gateway
        G-->>N: problem+json, requestId=abc<br/>X-Request-Id: abc
    else forwarded
        G->>S: X-Request-Id: abc
        S-->>G: response
        G-->>N: response
    end
```

nginx's `$request_id` is 32 hex characters without dashes. Both `problem.RequestID` and `ensureRequestID` keep an incoming id only if `uuid.Parse` accepts it, and `uuid.Parse` accepts that 32-character form. So nginx's id is kept, and the same id shows up in nginx, the gateway and the services. A client-sent value that isn't a UUID is replaced with a new one.
