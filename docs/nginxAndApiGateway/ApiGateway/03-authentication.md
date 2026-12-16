# 3. User authentication (JWT)

`middleware.JwtAuth` (`internal/middleware/auth.go`) checks that a normal user request carries a valid access token, then tells the services who the user is through trusted headers.

The gateway only holds Identity's **public** key. It can check tokens but never create them.

## 3.1 Decision flow

```mermaid
flowchart TD
    IN(["request"]) --> DEL["Delete client-sent headers<br/>X-User-Id · X-User-Role<br/>X-Campus-Id · X-Session-Id"]
    DEL --> I{"internal path?<br/>/api/v1/identity/internal/*<br/>/api/v1/housing/internal/*"}
    I -->|"yes"| E404["404 not_found<br/>log: blocked at the edge"]
    I -->|"no"| P{"partner path?<br/>/api/v1/partner or /api/v1/partner/*"}
    P -->|"yes"| NEXT1["next · PartnerAuth already checked it"]
    P -->|"no"| PUB{"public route?<br/>exact method + path"}
    PUB -->|"yes"| NEXT2["next · no token needed"]
    PUB -->|"no"| H{"Authorization:<br/>'Bearer' + token?"}
    H -->|"no / malformed"| E401a["401 invalid_token<br/>Missing or malformed Authorization header."]
    H -->|"yes"| V{"VerifyAccessToken"}
    V -->|"fails"| E401b["401 invalid_token<br/>Access token is invalid or expired."]
    V -->|"ok"| SET["Set X-User-Id · X-User-Role<br/>X-Campus-Id · X-Session-Id"]
    SET --> NEXT3["next"]
```

## 3.2 Step 1: remove spoofed identity headers

```go
r.Header.Del("X-User-Id")
r.Header.Del("X-User-Role")
r.Header.Del("X-Campus-Id")
r.Header.Del("X-Session-Id")
```

This runs **first, for every request**. Without it, a client could send `X-User-Role: admin` on a public route, and the service behind would trust it. After this step, any `X-User-*` header a service receives was set by the gateway.

```mermaid
sequenceDiagram
    participant A as Attacker
    participant G as Gateway
    participant S as Service
    A->>G: POST /api/v1/identity/auth/login<br/>X-User-Role: admin
    G->>G: delete X-User-Role
    G->>S: POST /identity/auth/login<br/>(no X-User-Role)
    Note over S: can't be tricked
```

## 3.3 Step 2: block internal endpoints

```go
func isInternalPath(Path string) bool {
    for _, svc := range []string{"/api/v1/identity/internal", "/api/v1/housing/internal"} {
        if Path == svc || strings.HasPrefix(Path, svc+"/") { return true }
    }
    return false
}
```

Services expose `/identity/internal/...` and `/housing/internal/...` for service-to-service calls (for example the partner keyset). These must never be reachable from the internet. The gateway answers `404` as if the path didn't exist, which hides that it does.

Internal callers (like the gateway's own keyset poller) call the service directly on `app_net`, never through the gateway's public entry.

## 3.4 Step 3: skip partner and public routes

**Partner paths** skip JWT completely. Partners authenticate with an API key, checked earlier by `PartnerAuth` ([04-partner-api.md](04-partner-api.md)).

**Public routes** come from `config/public_routes.yaml`. A request is public only if **both the method and the exact path** match:

| id | Method | Path |
|---|---|---|
| login | POST | `/api/v1/identity/auth/login` |
| register | POST | `/api/v1/identity/auth/register` |
| refresh | POST | `/api/v1/identity/auth/refresh` |
| logout | POST | `/api/v1/identity/auth/logout` |
| verify-email | POST | `/api/v1/identity/auth/verify-email` |
| resend-verification | POST | `/api/v1/identity/auth/resend-verification` |
| identity-healthz | GET | `/healthz` |
| housing-healthz | GET | `/api/v1/housing/healthz` |

Exact match means `GET /api/v1/identity/auth/login` or `POST /api/v1/identity/auth/login/extra` still need a token.

`logout` and `refresh` are public because they're authenticated by the **refresh cookie**, which Identity checks itself. The access token may already be expired when they're called.

## 3.5 Step 4: read the Bearer token

```go
parts := strings.Fields(r.Header.Get("Authorization"))
if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") { → 401 }
```

| Header | Result |
|---|---|
| `Authorization: Bearer eyJ...` | ✅ |
| `Authorization: bearer eyJ...` | ✅ (case-insensitive scheme) |
| missing | ❌ 401 |
| `Authorization: Basic abc` | ❌ 401 |
| `Authorization: Bearer` | ❌ 401 |
| `Authorization: Bearer a b` | ❌ 401 |

## 3.6 Step 5: verify the token

`auth.VerifyAccessToken` in `platform/go/auth/jwt.go`:

```mermaid
flowchart LR
    T["token"] --> A{"alg == RS256?"}
    A -->|"no (none, HS256...)"| X["reject"]
    A --> S{"signature valid<br/>with Identity public key?"}
    S -->|"no"| X
    S --> E{"exp present<br/>and in the future?"}
    E -->|"no"| X
    E --> I{"iss == campus-identity?"}
    I -->|"no"| X
    I --> AU{"aud == exactly<br/>[campus-api]?"}
    AU -->|"no"| X
    AU --> OK["claims:<br/>UserID · Role · CampusID · SessionID"]
```

| Check | Protects against |
|---|---|
| Only RS256 | `alg: none` tokens, and HS256 tokens signed with the public key as an HMAC secret |
| Signature with public key | Forged tokens |
| `exp` required | Tokens that never expire |
| `iss = campus-identity` | Tokens from another issuer |
| `aud = campus-api` only | Tokens meant for another system |

Access tokens live **10 minutes** (`JWT_ACCESS_TTL=10m` in Identity). The frontend refreshes them with the refresh cookie.

## 3.7 Step 6: forward the identity

| Header | From claim | Example |
|---|---|---|
| `X-User-Id` | `UserID` | `42` |
| `X-User-Role` | `Role` | `student` |
| `X-Campus-Id` | `CampusID` | `1` |
| `X-Session-Id` | `SessionID` | `981` |

Services read these headers instead of parsing the JWT again. A log line `request authenticated` is written with the same values.

## 3.8 Key handling

```mermaid
flowchart LR
    subgraph IDN["identity"]
        PK["jwt_private_key<br/>signs tokens"]
    end
    subgraph GWN["api-gateway"]
        PUB["jwt_public_key<br/>verifies tokens"]
    end
    SEC["Docker secrets<br/>/run/secrets/jwt_public_key"] --> PUB
    PK -.->|"same key pair"| PUB
```

The public key path comes from `JWT_PUBLIC_KEY_PATH` (`/run/secrets/jwt_public_key` in compose). It's loaded once at startup. Rotating the key means restarting the gateway.
