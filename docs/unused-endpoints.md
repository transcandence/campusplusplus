# Endpoints non utilisés par le frontend

Analyse des endpoints définis dans les fichiers `generated.go` des services Housing et Identity, comparés aux appels réellement effectués depuis `frontend/src` (via `platform/ts/api-client` et le dataProvider admin).

## Service Housing — `services/housing/api/internal/handler/generated.go`

| Méthode | Endpoint | Handler | Remarque |
|---|---|---|---|
| GET | `/housing/cleaning-requests` | `ListCleaningRequests` | Le front utilise `GET /housing/me/cleaning-requests` et `POST /housing/cleaning-requests` |
| GET | `/housing/healthz` | `Healthz` | Probe d'infrastructure, pas d'appel front |
| GET | `/housing/housekeeper-assignments` | `ListHousekeeperAssignments` | Méthode existante dans `housing.api.ts` (`listHousekeeperAssignments`) mais jamais appelée |
| POST | `/housing/housekeeper-assignments` | `AssignHousekeeper` | Méthode existante (`createHousekeeperAssignment`) mais jamais appelée |
| DELETE | `/housing/housekeeper-assignments/{assignmentId}` | `DeleteHousekeeperAssignment` | Absent du client TS/frontend |
| GET | `/housing/stays/{stayId}` | `GetStay` | Méthode existante (`getStay`) mais jamais appelée |

## Service Identity — `services/identity/api/internal/handler/generated.go`

| Méthode | Endpoint | Handler | Remarque |
|---|---|---|---|
| POST | `/identity/auth/resend-verification` | `ResendVerification` | Méthode existante (`resendVerification`) mais aucun appel dans le frontend |
| GET | `/identity/sessions` | `ListSessions` | Absent du client TS/frontend |
| DELETE | `/identity/sessions/{sessionId}` | `RevokeSession` | Absent du client TS/frontend |
| POST | `/identity/internal/partner-keys/introspect` | `IntrospectPartnerKey` | Endpoint interne/gateway uniquement |

## Notes

- Les endpoints d'administration `/identity/users` (`GET`, `POST`, `GET /{userId}`, `PATCH /{userId}`, `DELETE /{userId}`) **sont utilisés** via le dataProvider générique de `frontend/src/lib/admin/dataProvider.ts` (panneau admin).
- Les fichiers `partner/generated.go` ne sont pas utilisés par le frontend (intégrations partenaires/gateway uniquement) :
  - Housing : `GET /api/v1/partner/shifts`
  - Identity : `GET`, `POST /api/v1/partner/operators` ; `PUT`, `DELETE /api/v1/partner/operators/{operatorId}`
