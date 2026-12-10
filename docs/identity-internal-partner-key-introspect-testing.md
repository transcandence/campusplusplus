# Testing the partner key introspection endpoint

This is how I check `POST /identity/internal/partner-keys/introspect` locally.
The endpoint is called by the gateway to turn a partner's raw API key into a
company and campus. It is protected by a shared header, `X-Internal-Api-Token`.

## Start the service

From the repo root:

```bash
make up-identity
```

Wait until `docker compose -f infra/compose/docker-compose.yml --profile identity ps`
shows identity as `healthy`. It listens on `localhost:4040`.

The token lives in a secret file inside the container:

```bash
TOKEN=$(docker compose -f infra/compose/docker-compose.yml --profile identity \
  exec -T identity cat /run/secrets/internal_api_token | tr -d '\n')
echo ${#TOKEN}   # should print 64
```

From here on, `$URL` is `http://127.0.0.1:4040/identity/internal/partner-keys/introspect`.

## Auth checks

These don't need any data in the database.

No token at all:

```bash
curl -s -X POST $URL -H 'Content-Type: application/json' \
  -d '{"keyHash":"'"$(printf 'ab%.0s' {1..32})"'"}'
```

Wrong token:

```bash
curl -s -X POST $URL -H 'X-Internal-Api-Token: wrongwrongwrongwrongwrongwrongwrong' \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"'"$(printf 'ab%.0s' {1..32})"'"}'
```

The old header name, with the correct token value. This should still fail — if
it passes, the rename from `X-Internal-Token` is only half done:

```bash
curl -s -X POST $URL -H "X-Internal-Token: $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"'"$(printf 'ab%.0s' {1..32})"'"}'
```

All three come back as `401` with `"code":"invalid_internal_api_token"`.

## Request checks

Valid token, but a correct-format hash that isn't in the table. Expect `404`
with `partner_key_not_found`:

```bash
curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"'"$(printf 'ab%.0s' {1..32})"'"}'
```

Valid token, but a bad hash (wrong length). Expect `422` with `validation_failed`:

```bash
curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' -d '{"keyHash":"abcd"}'
```

## More request checks (no rows needed)

Run these with a valid token. Everything here is decided before the database is
touched, so they work on a fresh database.

Missing body entirely (no `-d`): `ShouldBindJSON` gets EOF and returns `422`
`validation_failed` with detail `Invalid request body`:

```bash
curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json'
# -> 422 validation_failed, "Invalid request body"
```

Malformed JSON (also a bind failure, same `422` and detail):

```bash
curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' -d '{"keyHash":'
# -> 422 validation_failed, "Invalid request body"
```

Valid JSON but the wrong shape (here `keyHash` is a number, not a string):
`422 validation_failed`, `Invalid request body`:

```bash
curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' -d '{"keyHash":123}'
# -> 422 validation_failed, "Invalid request body"
```

Uppercase hex is **accepted**: `hex.DecodeString` is case-insensitive, so a
valid hash in caps or mixed case reaches the lookup. With the active key from
the next section (use its hash upper-cased) it returns the same `200` as the
lowercase form:

```bash
curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"<active hash, UPPER-CASED>"}'
# -> 200, same body as the lowercase call
```

Odd-length or non-hex input decodes to something that is not 32 bytes, so it is
`422 validation_failed`, `keyHash must be a 64-character hex-encoded SHA-256
digest`:

```bash
# 63 hex chars (odd): valid hex, wrong length
curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"'"$(printf 'ab%.0s' {1..31})a"'"}'
# -> 422 validation_failed

# 64 chars, but one is not a hex digit
curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"'"$(printf 'ab%.0s' {1..31})zz"'"}'
# -> 422 validation_failed
```

> `500 internal_error` covers two cases the manual script cannot easily
> trigger: the handler has no repository configured, and the database lookup
> fails (e.g. postgres is down or the query errors). Dropping postgres while
> identity is running makes the second one observable (stop `postgres`, then
> call the endpoint with a valid hash and token). Both cases are covered
> deterministically by the handler tests (see the last section).

## Happy path and the two "not found" cases

These need real rows. Open a psql shell:

```bash
docker compose -f infra/compose/docker-compose.yml --profile identity \
  exec postgres psql -U campus -d campus_identity
```

Insert an active company, a suspended one, and three keys (one of them revoked).
`campuses` is populated by the migrations (`0001_init`), not by the dev seed;
`campuses.id = 1` is `rabat`. Confirm with
`SELECT id, code FROM campuses ORDER BY id;` and use any existing campus id.

```sql
INSERT INTO partner_companies(name, campus_id, status)
VALUES ('Active Co', 1, 'active'), ('Suspended Co', 1, 'suspended');

INSERT INTO partner_api_keys(company_id, key_hash, label)
SELECT id, sha256('active-key-demo'), 'active-key'
FROM partner_companies WHERE name = 'Active Co';

INSERT INTO partner_api_keys(company_id, key_hash, label)
SELECT id, sha256('revoked-key-demo'), 'revoked-key'
FROM partner_companies WHERE name = 'Active Co';

UPDATE partner_api_keys SET revoked_at = now() WHERE label = 'revoked-key';

INSERT INTO partner_api_keys(company_id, key_hash, label)
SELECT id, sha256('suspended-company-key'), 'suspended-key'
FROM partner_companies WHERE name = 'Suspended Co';

-- grab the hex hashes for the curl calls
SELECT label, encode(key_hash, 'hex') FROM partner_api_keys ORDER BY id;
```

`sha256()` is a `pgcrypto` function. If it is missing, run
`CREATE EXTENSION IF NOT EXISTS pgcrypto;` once, or compute the hashes with
`printf 'active-key-demo' | sha256sum` instead.

Now call the endpoint with each hash (paste the hex values from above):

```bash
curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"<active hash>"}'
# -> 200 {"campusId":1,"companyId":<active company id>,"keyId":<active key id>}

curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"<revoked hash>"}'
# -> 404 partner_key_not_found

curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"<suspended hash>"}'
# -> 404 partner_key_not_found
```

`companyId` and `keyId` are `BIGSERIAL`, so their values depend on what was
inserted before; only `campusId` is fixed (`1` for `rabat`). Compare them with
the ids the insert returned — e.g. `RETURNING id` on the inserts, or:

```sql
SELECT c.id AS company_id, k.id AS key_id
FROM partner_companies c JOIN partner_api_keys k ON k.company_id = c.id
WHERE k.label = 'active-key';
```

A successful lookup should also touch `last_used_at` on that key, and only that
one:

```sql
SELECT id, label, last_used_at FROM partner_api_keys ORDER BY id;
```

The active key has a timestamp, the revoked and suspended keys don't.

## Clean up

Remove the test rows when you're done:

```sql
DELETE FROM partner_api_keys
WHERE label IN ('active-key', 'revoked-key', 'suspended-key');
DELETE FROM partner_companies
WHERE name IN ('Active Co', 'Suspended Co');
```

## Running the unit tests instead

If you just want the handler-level checks without Docker:

```bash
cd services/identity/api
go test ./internal/handler/ -run 'InternalApiToken|IntrospectPartnerKey' -v
```

The handler tests use `httptest` and a fake `PartnerKeyIntrospector`, so they
need no database. They cover, for both `InternalApiTokenMiddleware` and the
`IntrospectPartnerKey` handler:

| Case | Expected |
|---|---|
| Missing / wrong / empty token | `401 invalid_internal_api_token` |
| Correct value under the old `X-Internal-Token` header | `401` |
| No body, malformed JSON, `keyHash` not a string | `422 validation_failed`, `Invalid request body` |
| `"abcd"`, 63 hex chars, non-hex chars | `422 validation_failed`, bad-digest detail |
| Uppercase and mixed-case hex | accepted (reaches the lookup) |
| Known active key | `200` with `campusId`/`companyId`/`keyId` |
| Unknown / revoked / inactive key (repo returns not-found) | `404 partner_key_not_found` |
| No repository configured | `500 internal_error` |
| Repository error | `500 internal_error` |

`make test-service-identity` runs the same tests as part of the full suite.

