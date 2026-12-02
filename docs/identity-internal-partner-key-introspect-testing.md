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

## Happy path and the two "not found" cases

These need real rows. Open a psql shell:

```bash
docker compose -f infra/compose/docker-compose.yml --profile identity \
  exec postgres psql -U campus -d campus_identity
```

Insert an active company, a suspended one, and three keys (one of them revoked).
`campuses.id = 1` exists after seeding; if not, pick any existing campus id.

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
# -> 200 {"campusId":1,"companyId":1,"keyId":1}

curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"<revoked hash>"}'
# -> 404 partner_key_not_found

curl -s -X POST $URL -H "X-Internal-Api-Token: $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"keyHash":"<suspended hash>"}'
# -> 404 partner_key_not_found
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

