# Disaster Recovery Runbook

This runbook covers the Tier 1 recovery paths for the Campus++ Compose stack.
It is written for the current single-host setup and the backup/restore tooling in
`infra/backup`.

## Recovery targets

| Target | Value |
| --- | --- |
| RPO | 24 hours or less |
| RTO, one database | 15–30 minutes |
| RTO, full stack on the same host | 30–60 minutes |
| RTO, rebuilt host | 1–4 hours, depending on host provisioning |

The RPO comes from the daily backup cron (`02:00 UTC`) in
`infra/backup/crontab`. The RTO is a rough estimate for the current data size,
not a guarantee.

Backups are stored in the `backup_data` Docker volume. They do **not** survive
host loss. Off-host copying is a separate, optional improvement; without it,
the host-loss scenario can only recover data that was copied somewhere else.

## Backup and restore commands

Create a backup manually:

```sh
make backup
```

Inspect the backup volume:

```sh
docker compose -f infra/compose/docker-compose.yml --profile backup run --rm \
  --entrypoint sh backup -c 'ls -lh /backups; cd /backups && sha256sum -c SHA256SUMS'
```

Restore one database:

```sh
make restore FILE=campus_identity_20261212T144722Z.dump DB=campus_identity
make restore FILE=campus_housing_20261212T144722Z.dump DB=campus_housing
```

`FILE` can be a bare file name inside `/backups` or an absolute path. The
restore script validates the archive, terminates connections to the target
database, drops and recreates it, restores the dump, and prints the public table
count.

Stop application writers before restoring:

```sh
docker compose -f infra/compose/docker-compose.yml stop identity housing api-gateway
```

After restoring an older dump, run migrations so the schema matches the
current application:

```sh
make migrate service=identity action=up
make migrate service=housing action=up
```

Restart the services afterward.

## Scenario 1 — Database volume lost

Use this when `postgres_data` is deleted, corrupted, or cannot be attached, but
the `backup_data` volume is still intact.

1. Confirm the volume names. The project prefix is usually `compose`:

   ```sh
   docker volume ls | grep -E 'postgres_data|backup_data'
   ```

2. Stop and remove the containers. Do **not** use `down -v`; that also removes
   `backup_data`.

   ```sh
   docker compose -f infra/compose/docker-compose.yml --profile all down
   ```

3. Remove only the Postgres volume, after confirming its exact name:

   ```sh
   docker volume rm compose_postgres_data
   ```

4. Start Postgres and wait until it is healthy:

   ```sh
   docker compose -f infra/compose/docker-compose.yml --profile backup up -d postgres
   docker compose -f infra/compose/docker-compose.yml --profile backup ps postgres
   ```

5. Restore both databases:

   ```sh
   make restore FILE=<latest identity dump> DB=campus_identity
   make restore FILE=<latest housing dump> DB=campus_housing
   ```

6. Start the application stack:

   ```sh
   docker compose -f infra/compose/docker-compose.yml --profile all up -d
   ```

7. Verify readiness:

   ```sh
   curl -i http://localhost:4040/readyz
   curl -i http://localhost:4041/readyz
   curl -i http://localhost:8080/livez
   ```

   Both service readiness checks should return `200`. The Gatus dashboard
   should return to green if it is running.

**RPO:** up to 24 hours. **RTO:** roughly 20–30 minutes for this data size.

## Scenario 2 — Bad migration

Use this when a migration leaves the schema or data in a bad state.

1. Stop writers:

   ```sh
   docker compose -f infra/compose/docker-compose.yml stop identity housing api-gateway
   ```

2. Prefer restoring the last known-good dump:

   ```sh
   make restore FILE=<last good identity dump> DB=campus_identity
   ```

   Do the same for `campus_housing` if the bad migration touched it.

3. Alternatively, run one down migration if it is known to be safe:

   ```sh
   make migrate service=identity action=down step=1
   ```

   Do not use this as the default. Many down migrations are lossy or depend on
   the exact schema state.

4. Bring the schema to the current version:

   ```sh
   make migrate service=identity action=up
   make migrate service=housing action=up
   ```

5. Restart the services and check `/readyz`.

**RPO:** up to 24 hours when restoring a dump. **RTO:** roughly 15–30 minutes.

## Scenario 3 — Host lost

This scenario only recovers data if the latest dumps were copied off the lost
host. The `backup_data` volume is local to the host and is lost with it. Without
an off-host copy, Tier 1 cannot restore the databases.

1. Install Docker, Docker Compose, git, and the basic build tools on the new
   host.

2. Clone the repository and check out the release or branch you are recovering.

3. Create the environment files and fill in the real values:

   ```sh
   make env
   ```

   At minimum, update `infra/compose/.env`, `api-gateway/.env`, and the service
   `.env` files. Do not copy real secrets from the repository; they are
   gitignored for a reason.

4. Restore the original secrets if you have them in secure escrow. If you do
   not, generate new development secrets:

   ```sh
   make secrets
   ```

   **See the JWT warning below before doing this.**

5. Start Postgres:

   ```sh
   docker compose -f infra/compose/docker-compose.yml --profile backup up -d postgres
   ```

6. Copy the off-host dumps into the `backup_data` volume, or restore them from
   whatever external location you use. Then run:

   ```sh
   make restore FILE=<identity dump> DB=campus_identity
   make restore FILE=<housing dump> DB=campus_housing
   ```

7. Run migrations if the dumps are older than the current code:

   ```sh
   make migrate service=identity action=up
   make migrate service=housing action=up
   ```

8. Start the stack and verify `/readyz` and the Gatus dashboard.

**RPO:** up to 24 hours **only if an off-host copy exists**. **RTO:** roughly
1–4 hours, depending on provisioning and image pulls.

## JWT key regeneration warning

`make secrets` generates new RSA JWT keys and new internal service tokens. The
files live under `infra/compose/secrets/` and are gitignored, so a rebuilt host
has none of them.

If you regenerate the JWT key pair:

- Access tokens signed with the old private key no longer verify. Existing
  users will need to obtain new access tokens.
- Refresh tokens are opaque and stored hashed in the `sessions` table. Whether
  they continue to work depends on whether that table was restored and whether
  the session rows are still valid.
- In practice, announce that users may be logged out and need to sign in again.
- Regenerating the internal tokens means every service must restart with the
  new values. Do not roll them out one service at a time.

If you have the original keys in secure escrow, restore them before starting
the services. Existing access tokens then remain valid. Regenerate keys only
when the old keys are lost or compromised.

## What this runbook does not cover

- Point-in-time recovery or WAL archiving. The RPO is the daily backup interval.
- Off-host or immutable backup storage. That is a Tier 2 improvement.
- Multi-region failover or database replicas.
- Backing up the Gatus SQLite history. The Gatus configuration is in git and is
  the important part; historical check data is not required for recovery.
- Backing up Prometheus or Grafana volumes. Dashboards are provisioned from git;
  metrics and local Grafana state are outside Tier 1.
- Secret escrow and rotation. The runbook tells you what happens when keys are
  regenerated, but it does not provide a vault.

## Demo verification

A safe end-to-end check on a running stack:

1. Start Postgres.
2. Run `make backup`.
3. Insert a sentinel row into `campus_identity`.
4. Run `make restore FILE=<the new identity dump> DB=campus_identity`.
5. Query for the sentinel row. It should be absent because it was created after
   the dump was taken.
6. Confirm the restored database has the expected public tables.

This proves that the backup is restorable and that the restore replaces the
database with the archived state.
