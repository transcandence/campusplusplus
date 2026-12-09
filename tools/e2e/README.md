# E2E — cleaning flow

`cleaning.sh` runs the real cleaning workflow through the HTTP API, the real
database and the real scheduler CLI.

## What it does

1. checks that postgres, identity and housing are running;
2. creates an isolated campus/residence (8 rooms + common areas);
3. registers a student and logs in through Identity;
4. creates active stays and pending requests;
5. books the first request over HTTP if the booking window is open;
6. verifies that a booking outside the window returns
   `422 outside_booking_window`;
7. assigns a seed operator to the isolated residence;
8. runs `cmd/scheduler --write` for that campus;
9. checks the student request became `scheduled`;
10. logs in as the operator, lists the shift and tasks, starts and completes
    the task;
11. verifies the request is `completed` and `last_cleaned_at` is stamped;
12. cleans up the isolated campus and restores the original assignment.

## Prerequisites

```bash
make up svc=identity
# or the equivalent: postgres + identity + housing are running

make seed-identity
# provides worker@campus.ma and supervisor@campus.ma
```

Identity and housing ports are used directly by default:

- identity: `http://localhost:4040`
- housing: `http://localhost:4041`

To run through the API gateway instead:

```bash
E2E_API_URL=http://localhost:8080/api/v1 tools/e2e/cleaning.sh
```

## Run

```bash
tools/e2e/cleaning.sh
# or
make e2e-housing
```

Useful variables:

| Variable | Default | Purpose |
|---|---|---|
| `E2E_API_URL` | — | Use one base URL (gateway) for both services. |
| `E2E_IDENTITY_URL` | `http://localhost:4040` | Identity base URL. |
| `E2E_HOUSING_URL` | `http://localhost:4041` | Housing base URL. |
| `E2E_PLAN_DATE` | tomorrow (Casablanca) | Plan date. |
| `E2E_OPERATOR_EMAIL` | `worker@campus.ma` | Operator account. |
| `E2E_KEEP=1` | unset | Keep the created rows for debugging. |

## Booking window

The script detects the local hour in `Africa/Casablanca`:

- **20:00–23:59** → it creates the first request through
  `POST /housing/cleaning-requests` and expects `201`;
- **outside the window** → it expects `422 outside_booking_window`, then seeds
  pending requests directly in the database so the scheduler/operator flow can
  still be tested at any time.

The booking-window logic itself is covered by unit tests with an injected
clock (`internal/service/cleaning_test.go`).
