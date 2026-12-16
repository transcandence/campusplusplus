# 4. Partner API authentication

External partners (companies working with a campus) call `/api/v1/partner/*` with an **API key** instead of a user JWT. The gateway checks the key **locally, from memory**, without calling Identity on every request.

## 4.1 The idea

```mermaid
flowchart LR
    subgraph IDN["identity"]
        DB[("partner keys<br/>stored as SHA-256 hashes")]
        KS["GET /identity/internal/partner-keys/keyset"]
        DB --> KS
    end

    subgraph GW["api-gateway"]
        POLL["Poller<br/>every 10s"]
        SNAP[("Snapshot<br/>hash → company, campus, key id")]
        PA["PartnerAuth middleware"]
        POLL -->|"replace"| SNAP
        PA -->|"Lookup(sha256(key))"| SNAP
    end

    KS -->|"keyset JSON + ETag"| POLL
    PARTNER(["Partner<br/>X-API-Key: raw key"]) --> PA
```

- Identity owns the keys and publishes the list of **hashes**.
- The gateway polls that list and keeps a copy in memory.
- On each partner request, the gateway hashes the key it received and looks it up in the copy.

A request costs one SHA-256 and one map lookup. Identity being slow or briefly down doesn't affect partner traffic.

## 4.2 PartnerAuth middleware

`internal/middleware/partner.go`. It only acts on `/api/v1/partner` and `/api/v1/partner/*`. Every other request passes straight through.

```mermaid
flowchart TD
    IN(["request"]) --> P{"partner path?"}
    P -->|"no"| NEXT0["next (untouched)"]
    P -->|"yes"| RK["read X-API-Key"]
    RK --> STRIP["strip client headers<br/>X-API-Key · X-Internal-Api-Token<br/>X-Internal-Token · X-Partner-*"]
    STRIP --> E{"key empty?"}
    E -->|"yes"| R1["401 missing_api_key<br/>result=missing"]
    E -->|"no"| L{"len > 128?"}
    L -->|"yes"| R2["401 invalid_api_key<br/>result=invalid"]
    L -->|"no"| SY{"snapshot synced?"}
    SY -->|"no"| R3["503 upstream_unavailable<br/>'starting up'<br/>result=unsynced"]
    SY -->|"yes"| ST{"age > 5 min?"}
    ST -->|"yes"| R4["503 + Retry-After: 5<br/>result=stale"]
    ST -->|"no"| LK{"sha256(key) in snapshot?"}
    LK -->|"no"| R5["401 invalid_api_key<br/>result=invalid"]
    LK -->|"yes"| RL{"per-key limiter allows?"}
    RL -->|"no"| R6["429 rate_limited + Retry-After<br/>result=limited"]
    RL -->|"yes"| SET["set X-Partner-Company-Id<br/>X-Partner-Campus-Id<br/>X-Partner-Key-Id<br/>result=ok"]
    SET --> NEXT["next"]
```

Each outcome increments `campus_gateway_partner_auth_total{result=...}`.

### Why each step exists

| Step | Reason |
|---|---|
| Read the key, then strip headers | The raw key must **never** reach the services or their logs. Spoofed `X-Partner-*` and internal token headers are removed too |
| Length limit (128) | Don't hash arbitrarily large input |
| Synced check | Right after startup the snapshot is empty. Answering "invalid key" would be a lie, so the gateway answers 503 |
| Staleness check (5 min) | If Identity hasn't confirmed the list for 5 minutes, a revoked key might still be in it. The gateway **fails closed** instead of trusting old data |
| Hash lookup | The gateway stores only hashes, so a memory dump doesn't leak usable keys |
| Per-key limiter | One partner can't flood the platform. See [05-rate-limiting.md](05-rate-limiting.md) |

Both 401 responses include `WWW-Authenticate: ApiKey realm="campus-partner"`.

After PartnerAuth, `JwtAuth` and `RateLimiter` see a partner path and skip their own checks.

## 4.3 The snapshot

`internal/partnerkeys/keyset.go`:

```go
type Snapshot struct {
    keys     atomic.Pointer[map[string]KeyInfo]   // sha256 hex → info
    syncedAt atomic.Int64                         // last confirmation time
}
```

| Method | Used by | Does |
|---|---|---|
| `Replace(keys, t)` | Poller | Swaps in a new map atomically |
| `Touch(t)` | Poller | Marks the current map as still valid (on 304) |
| `Lookup(hash)` | PartnerAuth | Map lookup |
| `Synced()` | PartnerAuth | `true` once a map has been stored |
| `Age(now)` | PartnerAuth, metrics | Time since the last `Replace` or `Touch` |

The map is **never modified in place**. The poller builds a new map and swaps the pointer. Requests reading the old map keep working, so there's no lock on the hot path.

```mermaid
sequenceDiagram
    participant R1 as Request A
    participant S as Snapshot pointer
    participant P as Poller
    participant R2 as Request B
    R1->>S: Load() → map v1
    P->>S: Store(map v2)
    R2->>S: Load() → map v2
    Note over R1: still reads v1 safely
```

## 4.4 The poller

`internal/partnerkeys/poller.go`, started in `main.go` with `go keysetPoller.Run(appCtx)`.

```mermaid
flowchart TD
    START(["Run(ctx)"]) --> F0["Refresh immediately"]
    F0 --> T["wait for ticker · 10s"]
    T --> F["Fetch(etag)<br/>GET {IDENTITY_URL}/identity/internal/partner-keys/keyset<br/>X-Internal-Api-Token · If-None-Match · timeout 2s"]
    F --> R{"result"}
    R -->|"304 Not Modified"| TOUCH["Touch: age reset<br/>refresh_total{not_modified}"]
    R -->|"error"| ERR["keep old snapshot, age grows<br/>log error<br/>refresh_total{error}"]
    R -->|"200, empty, previous had keys,<br/>first time"| REJ["keep old snapshot<br/>log warn<br/>refresh_total{rejected_empty}"]
    R -->|"200 with keys, or empty<br/>2 polls in a row"| APP["build new map, Replace<br/>save ETag<br/>refresh_total{ok}"]
    TOUCH --> OBS["update gauges<br/>keyset_entries · keyset_age_seconds"]
    ERR --> OBS
    REJ --> OBS
    APP --> OBS
    OBS --> T
    T -.->|"ctx canceled (SIGTERM)"| STOP(["return"])
```

### ETag and 304

The poller sends the last `ETag` in `If-None-Match`. If nothing changed, Identity answers `304` with no body. That's cheap for both sides, and the snapshot is still marked fresh.

### The empty-set guard

If Identity suddenly returns **zero keys** while the gateway had some, that's more likely a bug or a bad deploy than every partner being revoked at once. The poller ignores the first empty answer and only accepts it if the **next poll is empty too** (`emptySetConfirmations = 2`). This prevents one bad response from locking out every partner for 10 seconds.

### Response validation

`Client.Fetch` rejects the keyset if:
- status is not 200 or 304,
- the body is over **1 MiB**,
- `entries` is `null`,
- any `keyHash` isn't exactly 64 lowercase hex characters.

A rejected response counts as an `error`. The old snapshot stays.

### Keyset JSON

```json
{
  "generatedAt": "2026-12-16T10:00:00Z",
  "entries": [
    { "keyHash": "9f86d0...", "keyId": 7, "companyId": 3, "campusId": 1 }
  ]
}
```

## 4.5 Timeline: Identity goes down

```mermaid
sequenceDiagram
    participant P as Poller
    participant I as identity
    participant G as PartnerAuth
    participant C as Partner

    P->>I: poll
    I-->>P: 200 keyset
    Note over P: age = 0
    C->>G: request
    G-->>C: ✅ forwarded
    I--xP: identity down
    loop every 10s for 5 min
        P->>I: poll
        I--xP: error
        Note over P: old snapshot kept, age grows
        C->>G: request
        G-->>C: ✅ still forwarded
    end
    Note over G: age > 5 min
    C->>G: request
    G-->>C: 503 + Retry-After: 5
    I-->>P: back up, 200 keyset
    Note over P: age = 0
    C->>G: request
    G-->>C: ✅ forwarded
```

Partners keep working through short Identity outages, but not for longer than `PARTNER_KEYSET_MAX_STALENESS`.

## 4.6 Settings

| Env var | Default | Meaning |
|---|---|---|
| `IDENTITY_URL` | required | Base URL for the keyset call |
| `INTERNAL_API_TOKEN` / `INTERNAL_API_TOKEN_PATH` | required | Sent as `X-Internal-Api-Token` |
| `PARTNER_KEYSET_REFRESH` | `10s` | Poll interval |
| `PARTNER_KEYSET_TIMEOUT` | `2s` | HTTP timeout per poll |
| `PARTNER_KEYSET_MAX_STALENESS` | `5m` | Fail closed after this; must be ≥ refresh |
| `PARTNER_KEY_MAX_LEN` | `128` | Longest accepted `X-API-Key` |
| `PARTNER_RATE_LIMIT_PER_MIN` | `60` | Per-key limit |
