# API Gateway — Major Module (2 Points)

## 1. Overview

The API Gateway is a central entry point between external clients and the backend services of the Campus++ platform.

Instead of allowing clients to communicate directly with each backend service, requests pass through the API Gateway, which is responsible for routing, authentication, authorization-related request validation, rate limiting, fault isolation, and edge observability.

The gateway provides a centralized place to enforce cross-cutting concerns and makes communication between the frontend, external API consumers, and backend services more consistent and secure.

This module deserves **2 points as a major module** because it is not simply an HTTP proxy. It implements several independent but interconnected infrastructure responsibilities that are essential to the reliability, security, and maintainability of the platform.

## 2. Architecture and Request Flow

The API Gateway operates behind Nginx, which acts as the client-facing reverse proxy.

```text
                  External Clients
                         |
                         v
                  Nginx Reverse Proxy
                         |
                         v
                    API Gateway
                         |
          +--------------+--------------+
          |              |              |
          v              v              v
       Routing       Middleware     Observability
          |              |
          |       +------+------+
          |       |      |      |
          |       v      v      v
          |      JWT   Rate   Partner
          |      Auth  Limit  Authentication
          |
          +--------------+--------------+
                         |
                 Backend Services
                    /         \
                   v           v
              Identity       Housing
```

The gateway is responsible for forwarding requests to the appropriate backend based on the configured routes.

It also applies the required middleware before forwarding requests, so backend services do not need to independently implement every edge-level responsibility.

## 3. Main Implemented Features

### 3.1 Dynamic Routing and Configuration

The gateway uses an external YAML routes configuration instead of hardcoding backend destinations throughout the proxy implementation.

For example:

- `/api/v1/identity` is routed to the Identity service.
- `/api/v1/housing` is routed to the Housing service.
- `/healthz` is routed to the configured health-check destination.

The routing implementation supports:

- Configurable upstream destinations.
- Configurable path prefixes.
- Path rewriting through prefix stripping.
- Route validation during configuration loading.
- Longest-prefix matching to select the most specific route.
- Route configuration reload capabilities without requiring a complete application restart.

This makes the gateway easier to maintain and extend. Adding or changing a backend route can be handled through configuration rather than rewriting the proxy logic.

### 3.2 Authentication and Request Security

The gateway centralizes authentication for protected API requests.

It implements JWT authentication using an RSA public key to verify access tokens.

Its responsibilities include:

- Extracting Bearer tokens from the Authorization header.
- Verifying token signatures.
- Validating token claims.
- Rejecting missing, malformed, or invalid tokens.
- Extracting authenticated user information.
- Injecting trusted identity headers for downstream services.
- Removing client-supplied identity headers before authentication.

The gateway also distinguishes between public routes, protected routes, partner routes, and internal routes.

Public routes can bypass JWT authentication when explicitly configured. Internal endpoints are blocked from external access.

This prevents clients from simply supplying their own identity headers to impersonate another user.

### 3.3 Partner API Authentication

The gateway also supports authentication for external partner API consumers.

Partner requests are handled separately from normal user JWT authentication.

The implementation includes:

- API key authentication through the `X-API-Key` header.
- SHA-256 hashing of the received API key.
- Partner key introspection through the Identity service.
- Internal API token authentication for the introspection request.
- Separate rate limiting for partner API keys.
- Protection of internal partner-management endpoints.

The raw API key is not forwarded to backend services.

This provides a controlled way for external integrations to access permitted API routes without exposing internal authentication mechanisms.

### 3.4 Rate Limiting

The gateway implements rate limiting to prevent excessive API requests and protect backend services from abuse.

The rate limiter uses a token-bucket algorithm.

Its responsibilities include:

- Limiting requests based on the authenticated user.
- Applying separate limits to partner API keys.
- Returning HTTP `429 Too Many Requests` when a limit is exceeded.
- Providing retry information through the `Retry-After` header.
- Returning standardized error responses using Problem Details.
- Avoiding unnecessary rate-limit consumption for configured public routes.
- Cleaning up inactive limiter entries to control memory usage.

Rate limiting is implemented at the gateway level, allowing the platform to enforce request limits before traffic reaches the backend services.

### 3.5 Fault Isolation and Resilience

The gateway implements circuit-breaker protection to reduce the impact of backend failures.

Each upstream has its own circuit-breaker state, preventing failures in one backend from unnecessarily affecting other backends.

The circuit breaker has three states:

- **Closed:** Requests are forwarded normally.
- **Open:** Requests are rejected temporarily after the failure threshold is reached.
- **Half-Open:** A controlled probe is allowed to determine whether the backend has recovered.

The implementation includes:

- Failure tracking per upstream.
- Configurable failure thresholds.
- Automatic transition to the Open state.
- A recovery timeout.
- Controlled probe requests in the Half-Open state.
- HTTP `503 Service Unavailable` responses when the circuit is open.
- `Retry-After` information to indicate when clients may retry.

The gateway also configures upstream connection and response timeouts.

This prevents an unhealthy backend from consuming gateway resources indefinitely and helps isolate failures between services.

### 3.6 Edge Observability

The gateway exposes metrics that allow operators to monitor its behavior and understand API traffic.

It integrates Prometheus metrics and provides a metrics endpoint.

The observability implementation supports monitoring of:

- Incoming HTTP requests.
- Request counts.
- Request duration.
- HTTP response status codes.
- Gateway and middleware behavior.
- Backend request failures.

The metrics can be collected by Prometheus and visualized through Grafana.

This makes it possible to identify traffic spikes, increased latency, and backend communication problems.

## 4. Middleware and Request Processing

The gateway combines several middleware components into a request-processing pipeline.

The main responsibilities include:

1. **Metrics:** Collect request-level observability information.
2. **Partner Authentication:** Validate partner API credentials where applicable.
3. **JWT Authentication:** Verify user access tokens for protected routes.
4. **Rate Limiting:** Apply user-based limits while respecting public and partner routes.
5. **Reverse Proxy:** Forward validated requests to the correct upstream.

The middleware pipeline ensures that requests are validated and controlled before reaching the backend services.

Local gateway endpoints such as `/livez`, `/healthz`, and `/metrics` are also handled by the gateway itself where configured.

## 5. Error Handling and HTTP Standards

The gateway provides standardized error responses instead of exposing inconsistent internal errors directly to clients.

It uses the Problem Details format with the media type:

`application/problem+json`

This provides structured information such as:

- Error title.
- HTTP status.
- Error code.
- Error description.
- Request identifier.
- Request path.

The gateway also handles proxy-specific failures, including unavailable upstream services and open circuit breakers.

This improves consistency and makes debugging easier for both API consumers and developers.

## 6. Testing and Reliability

The gateway includes automated tests for its important components.

Testing covers areas such as:

- Configuration validation.
- JWT authentication.
- Public-route handling.
- Rate-limiter behavior.
- Missing and invalid user identifiers.
- Rate-limit rejection.
- Circuit-breaker state transitions.
- Reverse-proxy behavior.
- Middleware integration.

Concurrency-sensitive components are also tested using Go's race detector.

For example:

```bash
go test -race -count=1 ./...
```

This helps detect data races in components that handle concurrent HTTP requests.

## 7. Why the API Gateway Deserves 2 Points

The API Gateway deserves 2 points because its implementation covers multiple substantial infrastructure responsibilities rather than one isolated feature.

| Major responsibility | Engineering contribution |
|---|---|
| Dynamic routing | Configuration-driven routing, route validation, path rewriting, and reload capabilities |
| Security | JWT verification, trusted identity headers, public/internal route protection |
| Partner integration | API key authentication, introspection, and partner-specific request handling |
| Rate limiting | Token-bucket algorithm, user and partner limits, and rejection handling |
| Fault isolation | Per-upstream circuit breakers and recovery mechanisms |
| Observability | Prometheus metrics and Grafana integration |
| Reliability | Automated tests, timeout configuration, and concurrent-safety testing |

These responsibilities require different technical concepts and must work together correctly.

The module also has a direct impact on the entire platform:

- It protects backend services from unauthorized or excessive traffic.
- It provides a centralized routing layer.
- It supports external partner integrations.
- It reduces the impact of backend failures.
- It improves monitoring and troubleshooting.
- It reduces duplicated infrastructure logic across backend services.

## 8. Conclusion

The API Gateway is a major infrastructure module of Campus++.

Its implementation goes beyond basic request forwarding. It combines configurable routing, authentication, partner API security, rate limiting, fault isolation, resilience, standardized error handling, and observability into one central entry point.

Because it integrates multiple independent engineering responsibilities, protects the backend architecture, and improves the reliability and maintainability of the complete platform, the API Gateway justifies its classification as a **2-point major module**.