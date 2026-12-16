# 6. Reverse proxy and upstream transport

Once a request passed authentication and rate limiting, the gateway forwards it with Go's `httputil.ReverseProxy`, configured in `internal/proxy/proxy.go`:

```go
return &httputil.ReverseProxy{
    Director:     newDirector(routes),          // rewrite the request
    Transport:    circuitBreakerTransport,      // send it
    ErrorHandler: newErrorHandeler(),           // when sending fails
}, nil
```

## 6.1 The three pieces

```mermaid
flowchart LR
    IN(["request"]) --> D["Director<br/>pick route, rewrite URL,<br/>set X-Request-Id / X-Forwarded-*"]
    D --> CBT["CircuitBreakerTransport<br/>allow? record result"]
    CBT --> UT["UpstreamTransport<br/>http.Transport with timeouts"]
    UT --> UP(["identity / housing"])
    CBT -.->|"error"| EH["ErrorHandler<br/>404 / 502 / 503"]
    UT -.->|"error"| EH
```

| Piece | File | Job |
|---|---|---|
| Director | `director.go` | Decide where the request goes. See [02-routing.md](02-routing.md) |
| CircuitBreakerTransport | `circuit_breaker_Transport.go` | Wrap the real transport with a breaker per upstream. See [07-circuit-breaker.md](07-circuit-breaker.md) |
| UpstreamTransport | `transport.go` | Open and reuse TCP connections, enforce timeouts |
| ErrorHandler | `error.go` | Turn transport errors into `problem+json`. See [08-error-handling.md](08-error-handling.md) |

The transports are **stacked** like middleware, but for outgoing calls:

```go
upstreamTransport       := NewUpstreamTransport()
circuitBreakerTransport := NewCircuitBreakerTransport(upstreamTransport, routes)
```

## 6.2 What `httputil.ReverseProxy` does for free

```mermaid
flowchart TD
    A["clone the incoming request"] --> B["run Director"]
    B --> C["remove hop-by-hop request headers"]
    C --> D["append client IP to X-Forwarded-For"]
    D --> E["Transport.RoundTrip"]
    E --> F["remove hop-by-hop response headers"]
    F --> G["copy headers + status to client"]
    G --> H["stream body to client"]
    E -.->|"error"| I["ErrorHandler"]
```

- It handles WebSocket and `Upgrade` requests itself, if a service ever needs them.
- It keeps `TE: trailers`, which gRPC needs, even though `TE` is hop-by-hop.
- No `ModifyResponse` is set, so successful responses are never changed.

## 6.3 Hop-by-hop headers

A hop-by-hop header only describes **one connection**. A proxy must not forward it. End-to-end headers (`Authorization`, `Content-Type`, `Cookie`, ...) go all the way.

```mermaid
flowchart LR
    B["Browser"] -->|"hop 1<br/>own Connection, Keep-Alive"| N["nginx"]
    N -->|"hop 2<br/>Connection: removed"| G["Gateway"]
    G -->|"hop 3<br/>new Connection"| S["Service"]
```

`ReverseProxy` removes these on both request and response:

| Header | Describes |
|---|---|
| `Connection` | keep / close / upgrade this connection; can name more hop-by-hop headers |
| `Keep-Alive` | idle timeout and max requests on this connection |
| `Proxy-Connection` | old non-standard form of `Connection` |
| `Upgrade` | switch this connection to another protocol (WebSocket) |
| `Transfer-Encoding` | body framing on this hop (`chunked`) |
| `TE` | encodings and trailers this hop accepts (kept only as `TE: trailers`) |
| `Trailer` | headers that follow the body |
| `Proxy-Authenticate` | a proxy asking for login |
| `Proxy-Authorization` | credentials for a proxy |

Forwarding `Transfer-Encoding` blindly is the root of **HTTP request smuggling**, where two servers disagree on where one request ends. Letting the standard library handle it avoids that class of bug.

## 6.4 Upstream transport

`internal/proxy/transport.go`:

```go
dialer := &net.Dialer{ Timeout: 3 * time.Second, KeepAlive: 30 * time.Second }

&http.Transport{
    DialContext:           dialer.DialContext,
    ResponseHeaderTimeout: 5 * time.Second,
    IdleConnTimeout:       90 * time.Second,
    ExpectContinueTimeout: 1 * time.Second,
    MaxIdleConns:          100,
    MaxIdleConnsPerHost:   10,
}
```

| Setting | Value | Effect |
|---|---|---|
| Dial timeout | 3 s | A service that doesn't accept the TCP connection fails fast → 502 |
| TCP keepalive | 30 s | OS probes detect dead peers on idle connections |
| ResponseHeaderTimeout | 5 s | A service that accepts but doesn't answer headers within 5 s → 502 |
| IdleConnTimeout | 90 s | Unused pooled connections are closed after 90 s |
| ExpectContinueTimeout | 1 s | How long to wait for `100 Continue` before sending a body |
| MaxIdleConns | 100 | Pool size across all upstreams |
| MaxIdleConnsPerHost | 10 | Pool size per upstream (Go's default is only 2) |

### Timing of one call

```mermaid
gantt
    dateFormat  X
    axisFormat  %s s
    title Upstream call time budget
    section Connect
    TCP dial (max 3 s)            :0, 3
    section Wait
    Response headers (max 5 s)    :3, 8
    section Body
    Body streaming (bounded by server WriteTimeout 30 s) :8, 30
```

If an existing pooled connection is reused, the dial step is skipped.

### Connection reuse

```mermaid
sequenceDiagram
    participant G as Gateway transport
    participant H as housing:8080
    G->>H: TCP connect (first request)
    G->>H: request 1
    H-->>G: response 1
    Note over G: connection back in pool (≤10 per host)
    G->>H: request 2 (same connection)
    H-->>G: response 2
    Note over G: idle 90 s → closed
```

This is the gateway-side mirror of nginx's `keepalive 32` towards the gateway.

## 6.5 Server-side timeouts (incoming)

The gateway's own `http.Server` in `main.go` protects it from slow clients:

| Setting | Value | Protects against |
|---|---|---|
| `ReadHeaderTimeout` | 5 s | Slowloris: sending headers byte by byte |
| `ReadTimeout` | 30 s | Slow request bodies |
| `WriteTimeout` | 30 s | Handlers or clients that never finish |
| `IdleTimeout` | 60 s | Keep-alive connections from nginx that sit unused |
| `MaxHeaderBytes` | 16 KiB | Huge headers |

```mermaid
flowchart LR
    N["nginx"] -->|"server timeouts<br/>5s headers · 30s read/write · 60s idle"| G["Gateway"]
    G -->|"transport timeouts<br/>3s dial · 5s headers · 90s idle"| U["Upstream"]
```
