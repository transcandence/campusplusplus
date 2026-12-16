# 2. Routing

The gateway decides which service receives a request by matching the URL path against a table of prefixes in `config/routes.yaml`. Nothing about routing is hard-coded in Go.

## 2.1 The route table

```yaml
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: http://identity:8080
    strip_prefix: /api/v1

  - id: housing
    prefix: /api/v1/housing
    upstream: http://housing:8080
    strip_prefix: /api/v1

  - id: health
    prefix: /healthz
    upstream: http://identity:8080
    strip_prefix: ""

  - id: partner-shifts
    prefix: /api/v1/partner/shifts
    upstream: http://housing:8080
    strip_prefix: ""

  - id: partner
    prefix: /api/v1/partner
    upstream: http://identity:8080
    strip_prefix: ""
```

| Field | Meaning |
|---|---|
| `id` | Unique name, used in error messages |
| `prefix` | Path prefix that selects this route |
| `upstream` | Origin to forward to: scheme + host + port, no path |
| `strip_prefix` | Part of the path removed before forwarding (`""` = keep the path) |

```mermaid
flowchart LR
    GW["Gateway"]
    GW -->|"/api/v1/identity/*"| ID["identity:8080<br/>/identity/*"]
    GW -->|"/api/v1/partner/*"| ID2["identity:8080<br/>/api/v1/partner/*"]
    GW -->|"/healthz"| ID3["identity:8080<br/>/healthz"]
    GW -->|"/api/v1/housing/*"| HS["housing:8080<br/>/housing/*"]
    GW -->|"/api/v1/partner/shifts/*"| HS2["housing:8080<br/>/api/v1/partner/shifts/*"]
```

## 2.2 Validation at startup

`internal/config/routes.go` loads the file with `yaml.UnmarshalStrict` (unknown keys are errors) and validates every route. If anything is wrong, `main` exits and the gateway doesn't start.

```mermaid
flowchart TD
    F["routes.yaml"] --> Y{"strict YAML parse"}
    Y -->|"unknown field"| X["startup fails"]
    Y --> V1{"at least one route?"}
    V1 -->|"no"| X
    V1 --> V2{"id set and unique?"}
    V2 -->|"no"| X
    V2 --> V3{"prefix starts with /,<br/>no ? or #,<br/>already clean?"}
    V3 -->|"no"| X
    V3 --> V4{"prefix unique?"}
    V4 -->|"no"| X
    V4 --> V5{"upstream: http/https,<br/>has host, no user:pass,<br/>no path, no query?"}
    V5 -->|"no"| X
    V5 --> V6{"strip_prefix empty<br/>or a clean path?"}
    V6 -->|"no"| X
    V6 --> OK["routes loaded"]
```

"Clean" means `path.Clean(value) == value`: no trailing slash, no `//`, no `.` or `..`.

`public_routes.yaml` is validated the same way (unique ids and paths, method must be `GET` or `POST`). See [03-authentication.md](03-authentication.md).

## 2.3 Longest prefix wins

`proxy.NewProxy` turns the config into `route` structs, then sorts them:

```go
sort.SliceStable(routes, func(i, j int) bool {
    return len(routes[i].prefix) > len(routes[j].prefix)
})
```

The Director stops at the **first** route that matches, so the order matters. Sorting longest first guarantees the most specific route wins, whatever order the YAML uses.

```mermaid
flowchart LR
    REQ(["/api/v1/partner/shifts/42"]) --> R1{"/api/v1/partner/shifts<br/>len 22"}
    R1 -->|"match ✓"| HS["housing"]
    R1 -.->|"never reached"| R2{"/api/v1/partner<br/>len 15"}
    R2 -.-> ID["identity"]
```

Without the sort, `/api/v1/partner` could match first and partner shift requests would go to identity instead of housing.

`SliceStable` (instead of `Slice`) keeps routes of equal length in their YAML order, so the result is always the same.

## 2.4 Matching rule

A route matches when the path **equals** the prefix, or **starts with prefix + `/`**:

```go
if req.URL.Path != rt.prefix && !strings.HasPrefix(req.URL.Path, rt.prefix+"/") {
    continue
}
```

| Path | Prefix `/api/v1/housing` |
|---|---|
| `/api/v1/housing` | ✅ match |
| `/api/v1/housing/rooms` | ✅ match |
| `/api/v1/housingXYZ` | ❌ no match |

The `+ "/"` check prevents `/api/v1/housingXYZ` from being sent to housing by accident.

## 2.5 The Director: rewriting the request

`newDirector` in `internal/proxy/director.go` runs for every request that reaches the proxy:

```mermaid
flowchart TD
    IN(["request"]) --> RID["ensureRequestID<br/>keep X-Request-Id if it's a valid UUID,<br/>otherwise generate a new one"]
    RID --> SAVE["remember original Host"]
    SAVE --> LOOP{"first route that matches<br/>longest prefix first"}
    LOOP -->|"none"| NM["URL.Scheme = ''<br/>URL.Host = ''<br/>→ ErrorHandler returns 404"]
    LOOP -->|"match"| RW["URL.Scheme, URL.Host = upstream<br/>Host header = upstream host<br/>URL.Path = TrimPrefix(path, strip_prefix)<br/>URL.RawPath = ''"]
    RW --> XF["X-Forwarded-Proto: keep, or http/https<br/>X-Forwarded-Host: keep, or original Host"]
    XF --> OUT(["to transport"])
```

### Path rewriting examples

| Incoming path | Route | strip_prefix | Forwarded to |
|---|---|---|---|
| `/api/v1/identity/auth/login` | identity | `/api/v1` | `http://identity:8080/identity/auth/login` |
| `/api/v1/housing/rooms?page=2` | housing | `/api/v1` | `http://housing:8080/housing/rooms?page=2` |
| `/api/v1/partner/shifts/7` | partner-shifts | `""` | `http://housing:8080/api/v1/partner/shifts/7` |
| `/api/v1/partner/companies` | partner | `""` | `http://identity:8080/api/v1/partner/companies` |
| `/healthz` | health | `""` | `http://identity:8080/healthz` |
| `/api/v1/transport/x` | none | | `404 not_found` |

The query string is kept as is. `RawPath` is cleared so Go re-encodes the new path itself.

## 2.6 Headers the Director sets

| Header | Value | Why |
|---|---|---|
| `X-Request-Id` | Incoming value if it's a valid UUID, else a new UUID | Trace one request across nginx, gateway and services |
| `Host` | Upstream host, e.g. `housing:8080` | Upstreams see their own name |
| `X-Forwarded-Proto` | Kept from nginx (`https`), or `http`/`https` from the connection | Services know the client's original scheme |
| `X-Forwarded-Host` | Kept from nginx, or the original `Host` | Services can build absolute URLs |
| `X-Forwarded-For` | Appended by `httputil.ReverseProxy` itself | Client IP chain |

## 2.7 Adding a new service

To route a new `transport` service:

1. Add to `config/routes.yaml`:
   ```yaml
   - id: transport
     prefix: /api/v1/transport
     upstream: http://transport:8080
     strip_prefix: /api/v1
   ```
2. Add any public endpoints to `config/public_routes.yaml`.
3. If it has internal endpoints, add `/api/v1/transport/internal` to `isInternalPath` in `middleware/auth.go`.
4. Rebuild the gateway image (the YAML files are copied into the image).

A circuit breaker for `http://transport:8080` is created automatically. `normalizeRoute` in the metrics middleware already knows `/api/v1/transport`.
