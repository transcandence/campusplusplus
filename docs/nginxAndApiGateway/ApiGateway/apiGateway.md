# Campus++ API Gateway — Technical Documentation

## 1. Introduction

The Campus++ API Gateway is a Go-based service that acts as the single entry point between clients and backend services.

It receives incoming HTTP requests, applies authentication and rate limiting, identifies the appropriate backend service, and forwards requests through a reverse proxy.

The gateway also provides request monitoring, upstream failure protection, and standardized error responses.

### Main responsibilities

- Route client requests to the appropriate backend service.
- Authenticate requests using JWT access tokens.
- Apply rate limiting to protect backend services.
- Monitor HTTP traffic using Prometheus metrics.
- Protect backend services using circuit breakers.
- Handle upstream communication failures.
- Manage HTTP server startup and graceful shutdown.

## 2. Architecture Overview

The Campus++ architecture uses Nginx as the external entry point and the API Gateway as the central backend routing and security layer.

Nginx receives incoming client requests and forwards API requests to the API Gateway. The API Gateway then applies middleware, identifies the appropriate backend service, and forwards requests through its reverse proxy.

```text
                    Client
                       |
                       v
                     Nginx
                 (Entry Point)
                       |
                       v
                API Gateway
                       |
              +--------+--------+
              |                 |
          Middleware          Routing
              |                 |
        +-----+------+          |
        |            |          |
      Metrics     JWT Auth      |
                     |          |
                Rate Limiting   |
                     |          |
                     +----+-----+
                          |
                    Reverse Proxy
                          |
                   Circuit Breaker
                          |
                 +--------+--------+
                 |                 |
                 v                 v
              Identity           Housing
               Service           Service
```

### Component responsibilities

| Component | Responsibility |
|---|---|
| Client | Sends HTTP requests to the application |
| Nginx | Acts as the external entry point and forwards requests to the appropriate application service |
| API Gateway | Handles authentication, rate limiting, monitoring, and backend routing |
| Identity Service | Handles identity and authentication operations |
| Housing Service | Handles housing-related operations |

The API Gateway also exposes a Prometheus metrics endpoint for monitoring.

### Routing and authentication distinction

The gateway has a configured routing mechanism that determines which backend service receives a request.

Separately, the JWT authentication middleware maintains a public-route allowlist through `isPublicRoute()`.

Requests matching this allowlist bypass JWT authentication, while other requests must provide a valid access token.

**Important:** A public route does not mean that the request bypasses Nginx or the API Gateway. It only means that JWT authentication is skipped for that specific route.
## 3. Project Structure

The main API Gateway components are organized as follows:

| Path | Responsibility |
|---|---|
| `cmd/server/main.go` | Application entry point and HTTP server initialization |
| `internal/config/` | Environment and route configuration |
| `internal/middleware/` | JWT authentication, rate limiting, and metrics |
| `internal/proxy/` | Reverse proxy, routing, transport, circuit breaker, and error handling |
| `config/routes.yaml` | Backend routing definitions |

## 4. Application Initialization

The application starts by performing the following operations:

1. Loads environment variables and application configuration.
2. Loads the JWT public key used to verify access tokens.
3. Initializes the reverse proxy using the configured routes.
4. Creates the rate limiter.
5. Composes the middleware.
6. Registers health and Prometheus metrics endpoints.
7. Starts the HTTP server.

The middleware composition is:

```go
metricsProxy := middleware.Metrics(
    middleware.JwtAuth(
        publicKey,
        rateLimitedProxy,
    ),
)
```

The request execution order is:

1. Metrics
2. JWT Authentication
3. Rate Limiting
4. Reverse Proxy

This order ensures that authentication runs before rate limiting because the rate limiter uses the authenticated campus ID.

## 5. Request Lifecycle

When a client sends a request to the gateway:

1. The gateway receives the HTTP request.
2. The metrics middleware begins tracking the request.
3. JWT authentication checks whether the route is public or requires authentication.
4. Protected requests must provide a valid Bearer access token.
5. The gateway extracts verified identity information and adds internal identity headers.
6. The rate limiter checks whether the campus has available request capacity.
7. The reverse proxy identifies the matching backend route.
8. The request is prepared and forwarded to the upstream service.
9. The circuit breaker monitors the upstream result.
10. The gateway returns the response to the client and records request metrics.

## 6. Routing Configuration

Routes are defined in `config/routes.yaml`.

Each route contains:

- `id`: Unique route identifier.
- `prefix`: Public URL prefix matched by the gateway.
- `upstream`: Backend service address.
- `strip_prefix`: Path prefix removed before forwarding.

### Current configured routes

| Route | Public prefix | Upstream | Strip prefix |
|---|---|---|---|
| Identity | `/api/v1/identity` | `http://identity:8080` | `/api/v1` |
| Housing | `/api/v1/housing` | `http://housing:8080` | `/api/v1` |
| Health | `/healthz` | `http://identity:8080` | None |

Routes are sorted by prefix length, allowing more specific routes to be matched before broader ones.

The route configuration is validated during startup. Invalid or duplicate route definitions prevent the gateway from starting successfully.

## 7. Middleware

The gateway uses three main middleware components.

### 7.1 JWT Authentication

File: `internal/middleware/auth.go`

JWT authentication protects backend endpoints from unauthorized access.

The gateway:

- Checks whether the request matches a public route.
- Requires a Bearer access token for protected routes.
- Verifies the token using the configured RSA public key.
- Extracts user, role, campus, and session information.
- Adds verified identity information to internal request headers.

The identity headers are:

| Header | Purpose |
|---|---|
| `X-User-Id` | Authenticated user identifier |
| `X-User-Role` | User role |
| `X-Campus-Id` | User's campus identifier |
| `X-Session-Id` | Authenticated session identifier |

Client-supplied identity headers are removed before authentication to prevent clients from impersonating another user.

Unauthorized requests receive a standardized HTTP 401 Problem Details response.

### 7.2 Rate Limiting

File: `internal/middleware/ratelimit.go`

The gateway uses a token bucket algorithm to control incoming traffic.

The rate limiter maintains a separate bucket for each campus.

Current configuration:

| Setting | Value |
|---|---:|
| Bucket capacity | 100 tokens |
| Refill rate | 10 tokens/second |
| Inactive bucket timeout | 10 minutes |
| Cleanup interval | 1 minute |

Each protected request consumes one token. Tokens are replenished over time, up to the configured capacity.

If a bucket has no available tokens, the gateway responds with HTTP 429 Too Many Requests and includes a `Retry-After` header.

Public routes bypass rate limiting.

### 7.3 Metrics Middleware

File: `internal/middleware/metrics.go`

The metrics middleware collects information about HTTP requests handled by the gateway.

It exposes three main Prometheus metrics:

| Metric | Type | Purpose |
|---|---|---|
| `campus_gateway_http_requests_total` | Counter | Total number of HTTP requests |
| `campus_gateway_http_request_duration_seconds` | Histogram | HTTP request duration |
| `campus_gateway_http_requests_in_flight` | Gauge | Number of requests currently being processed |

Metrics are labeled using request method, normalized route, and HTTP status where applicable.

The metrics endpoint is exposed at:

`GET /metrics`

## 8. Reverse Proxy

Files: `internal/proxy/proxy.go`, `director.go`, `transport.go`

The reverse proxy forwards incoming requests to the appropriate backend service.

Its responsibilities include:

- Matching requests against configured routes.
- Selecting the correct upstream service.
- Rewriting the destination URL.
- Removing configured path prefixes.
- Preparing request headers.
- Forwarding requests through the configured HTTP transport.
- Handling upstream communication errors.

### 8.1 Request Director

The request director prepares each request before forwarding it.

It:

- Identifies the matching route.
- Rewrites the request scheme and host.
- Removes the configured path prefix.
- Ensures that every request has a valid request ID.
- Adds forwarding headers.

The forwarding headers include:

- `X-Forwarded-For`
- `X-Forwarded-Proto`
- `X-Forwarded-Host`

### 8.2 Hop-by-Hop HTTP Headers

Hop-by-hop headers are HTTP headers that apply only to a single connection between two HTTP peers.

They are not intended to be forwarded unchanged across multiple connections.

For example, a request travels through two separate connections:

```text
Client  ---- Connection 1 ---->  API Gateway
API Gateway ---- Connection 2 ----> Backend
```

The gateway acts as an intermediary and establishes a separate connection to the backend.

Therefore, connection-specific headers from the first connection must not automatically be forwarded to the second connection.

Examples of hop-by-hop headers include:

| Header | Purpose |
|---|---|
| `Connection` | Identifies connection-specific headers |
| `Keep-Alive` | Controls connection persistence |
| `Transfer-Encoding` | Specifies message transfer encoding |
| `Upgrade` | Requests a protocol upgrade |
| `Proxy-Authorization` | Supplies credentials to a proxy |

The gateway removes hop-by-hop headers to avoid forwarding connection-specific instructions to another connection.

It also handles headers nominated by the `Connection` header, which must be treated as hop-by-hop.

**Important:** Not every header should be removed. The gateway preserves selected headers required for authentication, request tracing, and internal identity propagation.

These include:

- `Authorization`
- `X-Request-Id`
- `X-User-Id`
- `X-User-Role`
- `X-Campus-Id`
- `X-Session-Id`

### 8.3 Upstream HTTP Transport

File: `internal/proxy/transport.go`

The upstream transport controls how the gateway communicates with backend services.

Its configuration includes:

| Setting | Value |
|---|---:|
| Connection timeout | 3 seconds |
| TCP keep-alive | 30 seconds |
| Response header timeout | 5 seconds |
| Idle connection timeout | 90 seconds |
| Expect-Continue timeout | 1 second |
| Maximum idle connections | 100 |
| Maximum idle connections per host | 10 |

Connection pooling allows the gateway to reuse existing connections instead of establishing a new connection for every request.

Timeouts prevent upstream communication from waiting indefinitely.

## 9. Circuit Breaker

Files: `internal/proxy/circuit_breaker.go`, `circuit_breaker_transport.go`

The circuit breaker protects backend services when they repeatedly fail.

A separate circuit breaker is created for each upstream service.

It has three states:

| State | Description |
|---|---|
| Closed | Requests are allowed normally |
| Open | Requests are temporarily blocked |
| Half-Open | A probe request is allowed to test recovery |

Current configuration:

- Failure threshold: 5 failures.
- Open state timeout: 30 seconds.
- After the timeout, the circuit allows a probe request.

Successful requests help close the circuit. Failed requests can reopen it.

The transport considers HTTP 500 and 503 responses, along with transport errors, as upstream failures. Successful 2xx and 3xx responses count as successes. Other responses and canceled or timed-out requests are treated as neutral.

This mechanism prevents continuous requests from overwhelming an unhealthy backend service.

## 10. Error Handling

File: `internal/proxy/error.go`

The reverse proxy uses a centralized error handler to return consistent error responses.

| Situation | HTTP status | Error code |
|---|---:|---|
| Circuit breaker is open | 503 | `circuit_breaker_open` |
| No matching upstream route | 404 | `not_found` |
| Upstream communication failure | 502 | `bad_gateway` |

Errors are returned using the `application/problem+json` content type.

Responses also include the request ID through `X-Request-Id`, helping correlate errors with gateway logs.

Authentication and rate-limiting middleware also return standardized Problem Details responses.

## 11. Configuration

The gateway uses environment variables and a YAML route configuration file.

| Variable | Purpose | Default |
|---|---|---|
| `PORT` | Gateway listening port | `:8080` |
| `JWT_PUBLIC_KEY_PATH` | Path to the JWT public key | Required |
| `ROUTES_CONFIG_PATH` | Route configuration file | `config/routes.yaml` |

The gateway also attempts to load environment variables from `../../.env`.

Route configuration is parsed and validated during application startup.

## 12. Observability and Server Lifecycle

### Observability

The gateway exposes Prometheus metrics through `/metrics`.

These metrics provide visibility into:

- Total HTTP requests.
- Request processing duration.
- Requests currently in progress.

Structured JSON logs are also used for authentication events and circuit breaker activity.

### HTTP Server

The gateway configures the following server timeouts:

| Setting | Value |
|---|---:|
| Read header timeout | 5 seconds |
| Read timeout | 30 seconds |
| Write timeout | 30 seconds |
| Idle timeout | 60 seconds |

### Graceful Shutdown

The gateway listens for `SIGINT` and `SIGTERM` signals.

When a shutdown signal is received:

1. The gateway starts graceful shutdown.
2. It allows up to 15 seconds for ongoing requests to finish.
3. If graceful shutdown fails, it attempts to force-close the server.
4. The application logs that the gateway has stopped.

This helps prevent abrupt termination during deployments or container shutdowns.

## 13. Summary

The Campus++ API Gateway provides a centralized entry point for backend services.

Its main capabilities include:

- **Routing:** Directs requests to Identity and Housing services.
- **Authentication:** Verifies JWT access tokens and propagates trusted identity information.
- **Rate Limiting:** Controls request volume per campus.
- **Reverse Proxy:** Forwards requests and manages upstream communication.
- **Circuit Breaker:** Protects backend services from repeated failures.
- **Observability:** Exposes Prometheus metrics and structured logs.
- **Error Handling:** Returns consistent HTTP Problem Details responses.
- **Lifecycle Management:** Supports server timeouts and graceful shutdown.

Together, these components provide a centralized and resilient communication layer between Campus++ clients and backend services.