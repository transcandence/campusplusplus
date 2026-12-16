# 1. Request lifecycle

This document follows one request from the moment nginx hands it to the gateway until the response goes back.

## 1.1 How the handler chain is built

`cmd/server/main.go` builds the chain from the inside out:

```go
gatewayProxy     := proxy.NewProxy(cfg.Routes)                          // innermost
rateLimitedProxy := rateLimiter.Middleware(gatewayProxy, cfg.Proutes)
protectedProxy   := middleware.JwtAuth(publicKey, rateLimitedProxy, cfg.Proutes)
partnerProxy     := middleware.PartnerAuth(partnerDeps, protectedProxy)
metricsProxy     := middleware.Metrics(partnerProxy)                    // outermost

mux.Handle("GET /livez",   livez)
mux.Handle("GET /metrics", promhttp.Handler())
mux.Handle("/",            metricsProxy)
```

So at runtime a request runs through them **from the outside in**:

```mermaid
flowchart LR
    MUX["ServeMux"] --> M["1 · Metrics"]
    M --> P["2 · PartnerAuth"]
    P --> J["3 · JwtAuth"]
    J --> R["4 · RateLimiter"]
    R --> X["5 · ReverseProxy"]
```

Each layer can either call `next.ServeHTTP(w, r)` to go deeper, or write a response and `return` to stop the request there.

## 1.2 The request path

```mermaid
flowchart TD
    IN(["Request from nginx"]) --> MUX{"ServeMux"}
    MUX -->|"GET /livez"| LZ["200 {status: ok}"]
    MUX -->|"GET /metrics"| PM["Prometheus text"]
    MUX -->|"everything else"| M["Metrics<br/>in_flight +1, start timer"]

    M --> P{"PartnerAuth<br/>/api/v1/partner/* ?"}
    P -->|"yes"| PK["check X-API-Key<br/>against keyset snapshot<br/>+ per-key limit"]
    PK -->|"ok"| J
    PK -->|"fail"| PE["401 / 429 / 503"]
    P -->|"no"| J

    J{"JwtAuth"}
    J -->|"/internal path"| JE1["404"]
    J -->|"partner or public route"| R
    J -->|"needs a token"| JV{"valid JWT?"}
    JV -->|"no"| JE2["401"]
    JV -->|"yes · set X-User-*"| R

    R{"RateLimiter"}
    R -->|"partner or public route"| D
    R -->|"user bucket has a token"| D
    R -->|"empty bucket"| RE["429"]

    D{"Director<br/>match a route?"}
    D -->|"no"| DE["404"]
    D -->|"yes · rewrite URL"| CB{"Circuit breaker<br/>open?"}
    CB -->|"open"| CE["503"]
    CB -->|"closed"| UP(["identity / housing"])
```

## 1.3 Request and response in time

```mermaid
sequenceDiagram
    autonumber
    participant N as nginx
    participant M as Metrics
    participant A as PartnerAuth + JwtAuth
    participant R as RateLimiter
    participant P as ReverseProxy
    participant C as CircuitBreakerTransport
    participant U as Upstream

    N->>M: GET /api/v1/housing/rooms
    M->>M: in_flight +1, start timer
    M->>A: next
    A->>A: strip spoofed headers, verify JWT,<br/>set X-User-Id / Role / Campus / Session
    A->>R: next
    R->>R: take one token from user bucket
    R->>P: next
    P->>P: Director: /api/v1/housing → housing:8080<br/>path becomes /housing/rooms
    P->>C: RoundTrip
    C->>C: breaker.Allow()
    C->>U: GET /housing/rooms
    U-->>C: 200 JSON
    C->>C: RecordSuccess
    C-->>P: response
    P->>P: drop hop-by-hop headers, copy the rest
    P-->>R: write status + body
    R-->>A: return
    A-->>M: return
    M->>M: requests_total{status=200} +1<br/>observe duration, in_flight -1
    M-->>N: 200 JSON
```

## 1.4 The response path

On the way back, only three places touch the response:

```mermaid
flowchart TD
    UP(["Upstream answers"]) --> CB{"CircuitBreakerTransport<br/>classify"}
    CB -->|"2xx / 3xx"| S["RecordSuccess"]
    CB -->|"500 / 503"| F["RecordFailure"]
    CB -->|"other status"| NT["RecordNeutral"]
    CB -->|"network error /<br/>breaker open"| EH["ErrorHandler<br/>writes problem+json"]

    S --> RP["ReverseProxy<br/>drop hop-by-hop headers<br/>copy headers + status<br/>stream body"]
    F --> RP
    NT --> RP

    RP --> MW["RateLimiter · JwtAuth · PartnerAuth<br/>nothing to do on the way back"]
    EH --> MW
    MW --> MET["Metrics<br/>record status + duration"]
    MET --> OUT(["to nginx"])
```

- The gateway **never modifies a successful upstream response**. There's no `ModifyResponse` hook.
- An upstream `500` still reaches the client as `500`. The circuit breaker only counts it.
- Metrics is the outermost layer, so it records every response, including errors written by inner layers.

## 1.5 Where a request can stop

| Layer | Status | When |
|---|---|---|
| PartnerAuth | 401 | missing, too long or unknown `X-API-Key` |
| PartnerAuth | 503 | keyset never loaded, or older than 5 minutes |
| PartnerAuth | 429 | partner key over its per-minute limit |
| JwtAuth | 404 | `/api/v1/identity/internal/*` or `/api/v1/housing/internal/*` |
| JwtAuth | 401 | missing, malformed, invalid or expired Bearer token |
| RateLimiter | 401 | `X-User-Id` missing or not a number (should never happen after JwtAuth) |
| RateLimiter | 429 | user bucket empty |
| ErrorHandler | 404 | no route matches the path |
| ErrorHandler | 503 | circuit breaker open for that upstream |
| ErrorHandler | 502 | upstream unreachable |

Details of each error are in [08-error-handling.md](08-error-handling.md).
