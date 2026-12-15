*This project has been created as part of the 42 curriculum by abousfih, abafahmi, slaissam, ehamza, kbouarfa.*

# Campus++

## Description

Campus++ is a campus housing management platform developed to centralize accommodation administration and streamline daily housing operations.

The platform connects students and campus staff through a unified digital environment, providing tools for student accommodation management, cleaning requests, scheduling and housekeeping operations.

It is built around a service-oriented backend architecture, a Next.js frontend and a shared API client.

## Project Overview

Campus++ provides different interfaces and capabilities depending on the user's role.

### Student Accommodation Management

The platform allows housing staff to manage student accommodation throughout its lifecycle:

- Search for students.
- Assign students to residences and accommodation units.
- Create and manage accommodation stays.
- Track planned, active, ended and cancelled stays.
- Perform check-in and check-out operations.
- View accommodation information.

### Cleaning Operations

The platform provides a workflow for requesting, scheduling and performing cleaning operations:

- Students submit cleaning requests.
- Students can express a preferred cleaning time slot.
- The scheduling system organizes requests according to operational constraints and available resources.
- Supervisors manage cleaning shifts and assign housekeepers.
- Housekeepers access their assigned tasks and update their progress.

## Key Features

### Authentication and Account Management

- User registration.
- Email verification.
- Login and session management.
- Access-token refresh.
- Logout and logout from all sessions.
- Profile viewing and updating.
- Session viewing and revocation.
- Role-based access control.
- Administrative user management.

### Student Accommodation

- Student lookup by email.
- Residence and accommodation-unit management.
- Student accommodation assignment.
- Stay creation and cancellation.
- Check-in and check-out.
- Accommodation status tracking.

### Cleaning Requests

- Cleaning request submission.
- Preferred time-slot selection.
- Request status tracking.
- Automated scheduling.
- Scheduling capacity and operational constraints.
- Handling of requests that cannot be scheduled.

### Housekeeping Operations

- Cleaning shift management.
- Housekeeper assignment.
- Task listing and tracking.
- Task status updates.
- Supervisor oversight of cleaning operations.

### Administration

- User listing and management.
- Account creation and updates.
- Account status and role management.
- Administrative access through a dedicated interface.

## Team Information

Campus++ was developed by five students from the 42 curriculum. All required team roles are assigned as follows, and every member also participates as a Developer (implementation, code reviews and testing):

| Login | Assigned role(s) | Responsibilities |
|---|---|---|
| `abafahmi` | Product Owner (PO) | Defines the product vision, prioritizes features, maintains the product backlog and validates completed work. Contributions: Identity database migrations, API Gateway, Nginx, Prometheus and Grafana. |
| `abousfih` | Project Manager / Scrum Master (PM) | Coordinates the team, organizes meetings, tracks progress and deadlines, and manages risks and blockers. Contributions: backend development, cleaning scheduling algorithm and session lifecycle. |
| `ehamza` | Technical Lead / Architect | Oversees technical decisions and architecture, ensures code quality and reviews critical changes. Contributions: backend development, Housing database migrations and internal gRPC communication. |
| `slaissam` | Developer | Implements assigned features, participates in code reviews and tests their work. Contributions: containerization, microservices infrastructure, Public API and backup/DR tooling. |
| `kbouarfa` | Developer | Implements assigned features, participates in code reviews and tests their work. Contributions: frontend development, shared TypeScript API client, design system and admin interface. |

## Project Management

The team organized its work using task tracking, online communication and regular in-person meetings.

- **Task management:** Jira was used to distribute tasks and follow development progress.
- **Communication:** The team initially used Discord and later moved to WhatsApp.
- **Meetings:** Regular in-person meetings were held at the library to discuss progress, coordinate tasks and address development issues.

## Architecture

Campus++ follows a service-oriented architecture that separates the frontend, API Gateway, backend services and databases.

### Architecture Diagram

```mermaid
flowchart TB
    Browser["User Browser"]
    Nginx["Nginx Reverse Proxy"]
    Frontend["Next.js Frontend"]
    Client["Shared TypeScript API Client"]
    Gateway["API Gateway"]
    Identity["Identity Service"]
    Housing["Housing Service"]
    IdentityDB[("Identity PostgreSQL Database")]
    HousingDB[("Housing PostgreSQL Database")]
    Shared["Shared Go Platform"]

    Browser --> Nginx
    Nginx --> Frontend
    Frontend --> Client
    Client --> Nginx
    Nginx --> Gateway

    Gateway -->|"HTTP"| Identity
    Gateway -->|"HTTP"| Housing
    Housing -->|"gRPC"| Identity

    Identity --> IdentityDB
    Housing --> HousingDB

    Shared -.-> Gateway
    Shared -.-> Identity
    Shared -.-> Housing
```

### Main Components

| Component | Responsibility |
|---|---|
| Next.js Frontend | Provides user interfaces for students, administrators and housing staff. |
| Shared TypeScript API Client | Centralizes frontend communication with backend APIs. |
| Nginx | Acts as the external reverse proxy and handles HTTPS traffic. |
| API Gateway | Routes incoming API requests and handles authentication-related gateway responsibilities. |
| Identity Service | Manages user accounts, authentication, sessions and identity-related data. |
| Housing Service | Manages residences, accommodation stays, cleaning requests, shifts and tasks. |
| Identity Database | Stores identity-related information. |
| Housing Database | Stores housing and cleaning-related information. |
| Shared Go Platform | Provides shared backend functionality used by the Go services. |

### Service Communication

- The frontend communicates with backend APIs through the shared TypeScript API client.
- Nginx forwards API requests to the API Gateway.
- The API Gateway communicates with the Identity and Housing services over HTTP.
- The Housing Service communicates with the Identity Service internally using gRPC for user-related operations.
- Each backend service manages its own PostgreSQL database.

## Technical Stack

### Frontend

| Technology | Purpose |
|---|---|
| Next.js 16 | React application framework |
| React 19 | User interface development |
| TypeScript | Static typing |
| Tailwind CSS 4 | Utility-based styling |
| CSS Modules | Component-scoped styling |
| Style Dictionary | Design token generation |
| React Admin Core | Administrative interface |
| React Hook Form | Form state management |
| Zod | Data validation |
| Lucide React | Icons |
| Vitest | Frontend testing |

### Backend

| Technology | Purpose |
|---|---|
| Go | Backend development |
| Gin | HTTP API framework |
| PostgreSQL | Relational database |
| pgx | PostgreSQL driver and toolkit |
| gRPC | Internal service communication |
| Protocol Buffers | gRPC service contracts |
| JWT | Token-based authentication |
| bcrypt | Password hashing |
| golang-migrate | Database migrations |
| OpenAPI | API contracts and documentation |
| oapi-codegen | Go code generation |
| Prometheus | Metrics collection |

### API Client and Code Generation

- OpenAPI specifications define the Identity and Housing API contracts.
- `openapi-typescript` generates TypeScript API types.
- `oapi-codegen` generates Go code from API specifications.
- A shared TypeScript API client centralizes frontend API communication.

### Infrastructure and Monitoring

| Technology | Purpose |
|---|---|
| Docker | Application containerization |
| Docker Compose | Multi-container orchestration |
| Nginx | Reverse proxy and HTTPS |
| Prometheus | Metrics collection |
| Grafana | Monitoring dashboards |
| cAdvisor | Container metrics |
| Nginx Exporter | Nginx metrics |
| PostgreSQL Exporter | Database metrics |
| Gatus | Service health monitoring |
| Mailpit | Local email testing |

### Technical Choices and Justifications

**PostgreSQL (database choice).** Campus++ stores highly relational data: campuses, users and roles, residences, buildings, floors, dorm units, stays, cleaning requests arranged into shifts and tasks. PostgreSQL was chosen for its strong relational model (foreign keys, constraints, enums, transactions), reliable ACID guarantees, and mature tooling in our stack: `pgx` as a native Go driver, `golang-migrate` for versioned schema changes, `postgres_exporter` for monitoring and `pg_dump`/`pg_restore` custom-format archives for backups. Each service owns a separate database (`campus_identity`, `campus_housing`), so schemas remain isolated, migrations evolve independently, and no service directly queries another service's tables.

**Go and Gin (backend).** Go produces fast compiled binaries with a small container footprint, strong static typing and first-class concurrency (goroutines), which fits the concurrent API Gateway, the batch cleaning scheduler and the I/O-bound services. Gin provides lightweight HTTP routing, middleware and request binding without hiding the standard library. The shared `platform/go` packages keep authentication, configuration, health checks, observability and gRPC helpers consistent across services.

**Next.js, React and TypeScript (frontend).** Next.js provides App Router routing, Server Components, metadata handling and a clean build pipeline; React is used for reusable interactive interfaces; TypeScript adds static typing across pages, forms and API data. The OpenAPI-generated TypeScript types keep the frontend aligned with backend contracts, reducing integration errors.

**Contract-first APIs with OpenAPI.** Identity and Housing contracts are defined in OpenAPI before implementation. `oapi-codegen` generates Go server interfaces and types, `openapi-typescript` generates client types, and `make gen target=all check=1` detects stale generated code. This keeps frontend and backend consistent, documents the API, and supports the Partner Public API with explicit, versioned contracts.

**API Gateway and microservices.** Splitting Identity, Housing and the API Gateway separates responsibilities and data ownership. The gateway centralizes edge concerns (routing, JWT validation, per-campus and per-key rate limiting, circuit breaking, partner-key synchronization, header sanitization and metrics) so backend services stay focused on business logic and are protected from traffic spikes and cascading failures. REST/JSON is used for browser and external-facing endpoints, while gRPC/Protobuf is used for typed internal calls from Housing to Identity.

**Nginx and HTTPS.** Nginx terminates TLS (TLSv1.2 and TLSv1.3, HTTP/2 enabled), redirects HTTP traffic to HTTPS, serves as the single external reverse proxy in front of the frontend and API Gateway, and adds a first layer of rate limiting.

**Authentication and session security.** Short-lived JWT access tokens keep request authentication stateless, refresh tokens in HttpOnly cookies with rotation limit exposure to XSS, bcrypt protects stored passwords, and server-side session records enable revocation, logout-all and reuse detection.

**Docker Compose, monitoring and backups.** Docker Compose makes the multi-service environment reproducible and deployable with a single command, with persistent volumes and health checks. Prometheus, Grafana, cAdvisor and dedicated exporters provide standard, low-overhead metrics and dashboards; Gatus provides an independent status page; custom-format PostgreSQL backups with checksums and restore scripts provide a tested disaster-recovery path.

## Database Design

Campus++ uses two separate PostgreSQL databases to maintain service ownership and isolate data.

### Identity Database

The Identity database is managed by the Identity Service.

It stores identity-related information, including:

- User accounts and profiles.
- Authentication sessions.
- Email verification information.
- User settings.
- Partner-related information.

### Housing Database

The Housing database is managed by the Housing Service.

It stores housing and cleaning-related information, including:

- Residences.
- Accommodation units.
- Student stays.
- Cleaning requests.
- Cleaning shifts.
- Cleaning tasks.
- Housekeeper assignments.

### Database Separation

Each service owns its database and manages its own schema and migrations.

When the Housing Service needs identity-related information, it communicates with the Identity Service through internal gRPC communication rather than directly querying the Identity database.

### Database Migrations

Database schema changes are managed using `golang-migrate`.

Identity and Housing maintain separate migration files, allowing each service to evolve its database independently.

Migration files are located in the respective backend service directories.

## Security and Authentication

Security is implemented across the frontend, API Gateway and backend services.

### Authentication

- JWT access tokens are used for authenticated API requests.
- Refresh tokens are stored in HttpOnly cookies.
- Refresh-token rotation is implemented.
- Passwords are hashed using bcrypt.
- Email verification is required for account activation.

### Session Management

Users can:

- View their active sessions.
- Revoke individual sessions.
- Log out from all sessions.

### Authorization

- Role-based access control determines which operations users can perform.
- The API Gateway validates JWT authentication for protected requests.
- Backend services enforce authorization rules for their operations.
- Partner API key authentication is supported for partner-facing access.

### Network Security

- Nginx acts as the external reverse proxy.
- HTTPS is configured using TLS 1.2 and TLS 1.3.
- HTTP traffic on port 80 is redirected to HTTPS.
- Rate limiting is configured at the reverse proxy layer.

The local development environment uses a self-signed TLS certificate, so browsers may display a certificate warning.

## Monitoring, Logging and Backups

Campus++ includes monitoring and backup infrastructure to help observe application health and protect persistent database data.

### Monitoring

The monitoring stack includes:

- **Prometheus:** Collects metrics from application and infrastructure targets.
- **Grafana:** Provides dashboards for monitoring.
- **cAdvisor:** Collects container resource metrics.
- **Nginx Exporter:** Exposes Nginx metrics.
- **PostgreSQL Exporter:** Exposes PostgreSQL metrics.
- **Gatus:** Checks service health endpoints.

Prometheus is configured with a 15-second scrape interval.

Configured alert rules cover conditions such as:

- Campus services being unavailable.
- PostgreSQL instances being unavailable.
- Elevated API Gateway HTTP 5xx responses.
- High API Gateway request latency.

### Backups

The backup infrastructure includes:

- Scheduled daily PostgreSQL backups at 02:00.
- PostgreSQL custom-format archive files.
- Retention of the seven most recent backups per database.
- SHA-256 checksum generation.
- Database restoration scripts.

Backups are stored in local persistent storage; off-site backup storage is not part of the current implementation.

## Features List

| Area | Feature | Description | Contributors |
|---|---|---|---|
| Authentication | Registration & email verification | Email/password registration with account activation through email verification (Mailpit in local development). | `abafahmi`, `abousfih`, `kbouarfa` |
| Authentication | Login & session management | JWT access tokens, refresh tokens in HttpOnly cookies with rotation, session listing, individual revocation and logout-all. | `abousfih`, `abafahmi` |
| Profiles | Profile management | Users can view and update their profile information; role-specific dashboards are provided for each role. | `abafahmi`, `kbouarfa` |
| Administration | Advanced permissions system | Role-based access (`student`, `admin`, `guest`, `worker`); admin console with user CRUD, suspend/reactivate and role-specific views. | `abafahmi`, `kbouarfa`, `ehamza`, `abousfih` |
| Housing | Residences & units | Management of residences, buildings, floors and dorm units, including filters by residence, floor, type and occupancy. | `ehamza`, `abousfih`, `kbouarfa` |
| Housing | Stays & assignments | Student lookup by email, assignment to accommodation units, stay lifecycle (planned, active, ended, cancelled), check-in and check-out. | `ehamza`, `abousfih`, `kbouarfa` |
| Cleaning | Request submission | Students submit cleaning requests with a preferred time slot within the 20:00–23:59 booking window; request statuses and rejection reasons are tracked. | `abousfih`, `ehamza`, `kbouarfa` |
| Cleaning | Automated scheduling | Batch scheduler at the 07:00 cutoff allocates tasks into morning/afternoon shifts with capacity, travel-time, fairness and 7-day rolling constraints. | `abousfih`, `ehamza` |
| Cleaning | Supervisor shift management | Supervisors view cleaning shifts, assign housekeepers and manage cleaning operations. | `abousfih`, `ehamza`, `kbouarfa` |
| Cleaning | Housekeeper tasks | Housekeepers access their assigned tasks and update task progress/status. | `abousfih`, `ehamza`, `kbouarfa` |
| API | Public Partner API | External API authenticated with `X-API-Key`, rate limited, documented with OpenAPI, exposing operator and shift endpoints. | `slaissam`, `abafahmi` |
| API | Internal gRPC communication | Housing queries Identity through typed protobuf/gRPC contracts with internal-token interceptors, deadlines and error mapping. | `ehamza` |
| API | API Gateway | Configuration-driven routing, JWT validation, circuit breaker, campus/per-key rate limiting, partner-key synchronization and Prometheus metrics. | `abafahmi`, `slaissam` |
| Search | Advanced search & filters | Admin user search with debounced text query, role/status/campus filters, sorting and pagination; housing endpoints with optional filters. | `kbouarfa`, `ehamza`, `abafahmi` |
| UI | Design system & legal pages | Reusable UI components, design tokens, light/dark themes and responsive layouts; Privacy Policy and Terms of Service pages accessible from the footer. | `kbouarfa` |
| Operations | Monitoring & alerting | Prometheus scraping and exporters, Grafana dashboard, custom alert rules and secured monitoring access. | `abafahmi` |
| Operations | Health checks & backups | Health/readiness endpoints, Gatus status page, daily PostgreSQL backups with checksums, restore scripts and disaster-recovery runbook. | `slaissam`, `abafahmi` |
| Operations | Deployment | Docker Compose multi-service stack with Nginx TLS, persistent volumes and single-command startup. | `slaissam`, `abafahmi` |
| Platform | Multi-user support | Multiple users can be authenticated and act concurrently while services handle simultaneous requests without shared-state corruption. | All team members |

## Modules

Campus++ claims a total of **19 points** across the following Major and Minor modules. Each module is listed with its category, type, points, contributors, implementation details and justification.

| Category | Module | Type | Points | Contributors |
|---|---|---|---|---|
| Web | Use a framework for both the frontend and backend | Major | 2 | `kbouarfa`, `ehamza`, `abousfih`, `abafahmi`, `slaissam` |
| Web | Public API | Major | 2 | `slaissam` |
| Web | Custom design system | Minor | 1 | `kbouarfa` |
| Web | Advanced search with filters, sorting and pagination | Minor | 1 | `kbouarfa`, `ehamza`, `abafahmi` |
| User Management | Advanced permissions system | Major | 2 | `abafahmi`, `kbouarfa`, `ehamza`, `abousfih` |
| DevOps | Monitoring with Prometheus and Grafana | Major | 2 | `abafahmi` |
| DevOps | Backend as microservices | Major | 2 | `slaissam`, `abousfih`, `ehamza`, `abafahmi` |
| DevOps | Health check, status page, automated backups and disaster recovery | Minor | 1 | `slaissam` |
| Modules of choice | Cleaning scheduling and optimization algorithm | Major | 2 | `abousfih`, `ehamza` |
| Modules of choice | API Gateway (circuit breaker, rate limiting, routing and partner-key synchronization) | Major | 2 | `abafahmi`, `slaissam` |
| Modules of choice | Secure session and token lifecycle management | Minor | 1 | `abousfih`, `abafahmi` |
| Modules of choice | Internal gRPC service communication (protobuf contracts, code generation, interceptors) | Minor | 1 | `ehamza` |
| **Total** | | | **19** | |

### Web

#### Use a framework for both the frontend and backend — Major (2 points)

**Contributors:** `kbouarfa`, `ehamza`, `abousfih`, `abafahmi`, `slaissam`

**Implementation:** The frontend uses Next.js 16 (App Router) with React 19 and TypeScript. The backend services use Go with the Gin HTTP framework: `services/identity/api`, `services/housing/api` and `api-gateway`, with shared backend packages in `platform/go` and a generated shared TypeScript API client in `platform/ts`.

**Justification:** A frontend framework provides structured routing, component composition and SSR support; a backend framework provides routing, middleware, validation and a clear HTTP API structure. Using frameworks on both sides keeps the codebase structured, testable and maintainable.

#### Public API — Major (2 points)

**Contributors:** `slaissam`

**Implementation:** Campus++ exposes a Partner Public API through the API Gateway under `/api/v1/partner/*`:

- Identity: `GET /api/v1/partner/operators`, `POST /api/v1/partner/operators`, `PUT /api/v1/partner/operators/{operatorId}`, `DELETE /api/v1/partner/operators/{operatorId}`.
- Housing: `GET /api/v1/partner/shifts`.

This provides at least 5 endpoints covering GET, POST, PUT and DELETE operations.

Security and rate limiting:

- Partner requests are authenticated with an `X-API-Key` header validated only by the API Gateway.
- Keys are stored hashed and resolved through a synchronized snapshot of active keys.
- Unknown, revoked keys or inactive partner companies are rejected with `401`.
- Per-key rate limiting is enforced in the API Gateway, complemented by Nginx rate limiting.
- HTTPS is enforced for external access.

Documentation:

- Postman collection, partner testing guide and implementation walkthrough in `docs/`.

#### Custom design system — Minor (1 point)

**Contributor:** `kbouarfa`

**Implementation:** Campus++ includes a custom design system built on Tailwind CSS 4, CSS variables and centralized design tokens generated with Style Dictionary (`frontend/style-dictionary.config.mjs`, `frontend/src/styles/generated/tokens.css`). It defines typography, colors, spacing, border radii and light/dark theme variables.

Reusable components in `frontend/src/components/ui/` include (more than 10): Button, Input, Card, Badge, Avatar, Select, Dialog, DropdownMenu, Tooltip, Sheet, Drawer, Breadcrumb, Pagination, Switch, Checkbox, Textarea, Skeleton, Separator, FormField, PasswordInput and StatusBadge. Icons are provided by Lucide React.

**Justification:** The design system enforces visual consistency, supports theming and provides reusable, accessible UI primitives shared across the application.

#### Advanced search with filters, sorting and pagination — Minor (1 point)

**Contributors:** `kbouarfa`, `ehamza`, `abafahmi`

**Implementation:**

- The admin user list provides a debounced text search (`q`), filters by role, status and campus, sortable columns (default sort on `createdAt`), and pagination.
- Housing API endpoints support optional filters: stays, cleaning tasks and shifts, residences by campus, and dorm units by residence, floor, type and occupancy.
- Dedicated filter bars are integrated into the management interfaces.

**Justification:** Management interfaces handle large volumes of users, stays and accommodation units; server-backed filtering, sorting and pagination keep queries fast and usable.

### User Management

#### Advanced permissions system — Major (2 points)

**Contributors:** `abafahmi`, `kbouarfa`, `ehamza`, `abousfih`

**Implementation:**

- Roles: `student`, `admin`, `guest` and `worker` (with worker sub-roles).
- Administrators can list, view, create, update and delete users, as well as suspend and reactivate accounts.
- A dedicated admin console (`/admin`) uses a React Admin-based interface and is restricted to administrators; non-admin users receive an access-denied view.
- Different interfaces and actions are provided by role: student, housekeeper, housekeeper supervisor, housing manager and housing operator.
- The API Gateway validates JWT authentication for protected requests, and backend services enforce role-based authorization.

**Justification:** A role-based system implements least-privilege access: users only see and perform the actions allowed for their role, while administrative operations are isolated in a protected console.

### DevOps

#### Monitoring with Prometheus and Grafana — Major (2 points)

**Contributor:** `abafahmi`

**Implementation:**

- Prometheus scrapes the API Gateway, Identity, Housing, Nginx exporter, PostgreSQL exporter and cAdvisor every 15 seconds.
- Custom alert rules cover service unavailability, PostgreSQL unavailability, elevated API Gateway HTTP 5xx rate and high API Gateway p95 latency.
- Grafana is provisioned with the Prometheus datasource and a custom `campus-overview` dashboard.
- Grafana access is secured with configured admin credentials and anonymous access is disabled.

**Justification:** Monitoring provides visibility into service health, infrastructure resources and API performance, and alerting enables early detection of failures and regressions.

#### Backend as microservices — Major (2 points)

**Contributors:** `slaissam`, `abousfih`, `ehamza`, `abafahmi`

**Implementation:** The backend is split into loosely coupled services with clear responsibilities:

- `api-gateway`: single entry point for routing, authentication validation, rate limiting and upstream protection.
- `services/identity`: user accounts, authentication, sessions, roles and profiles.
- `services/housing`: residences, accommodation units, stays, cleaning requests, shifts and tasks.

Each service owns its own PostgreSQL database (`campus_identity`, `campus_housing`) and migrations. Services expose HTTP REST APIs and Housing communicates internally with Identity over gRPC: protocol contracts are defined in `services/identity/contracts/proto/identity/v1/internal.proto` (`GetUser`, `LookupUserByEmail`), generated with `buf`, and secured with an internal token and interceptors for request ID and recovery.

**Justification:** Separate services with data ownership allow independent evolution, clear interfaces and fault isolation. REST is used for external/API communication and gRPC for efficient internal service-to-service calls.

#### Health check, status page, automated backups and disaster recovery — Minor (1 point)

**Contributors:** `slaissam`

**Implementation:**

- Health endpoints `/healthz`, `/livez` and `/readyz` include database readiness checks (`/healthz` is kept as an alias of `/livez`).
- A Gatus status page (`Campus++ Status`) monitors Identity, Housing, API Gateway and Frontend endpoints.
- Automated daily PostgreSQL backups run at 02:00 via cron using custom-format archives, with retention of the seven most recent backups per database and SHA-256 checksum generation.
- Restoration scripts validate archives, terminate connections, recreate the database and restore dumps.
- A disaster recovery runbook documents recovery targets and procedures (`docs/disaster-recovery.md`).

**Justification:** Health checks and the status page provide operational visibility; backups and documented recovery procedures protect persistent data and reduce downtime in failure scenarios.

### Modules of choice

#### Cleaning scheduling and optimization algorithm — Major (2 points)

**Contributors:** `abousfih`, `ehamza`

**Implementation:** The Housing Service implements an automated batch cleaning scheduler (`services/housing/api/internal/scheduler`) triggered at the 07:00 cutoff. Students submit requests between 20:00 and 23:59 for the next day; requests stay pending until the cutoff and are then scheduled or rejected with explicit reasons (`no_capacity`, `no_shift`, `stay_ended`, `expired`).

The scheduler includes:

- Allocation of cleaning tasks to morning (08:00–12:00) and afternoon (13:00–17:00) shifts with a 240-minute capacity per shift.
- Task durations based on task type and travel-time calculations between buildings.
- Alpha-share allocation with largest remainder, half-day local search, travel-aware bin packing, consolidation and global morning/afternoon balancing.
- Cross-day fairness with a rolling 7-day rule based on `dorm_units.last_cleaned_at`.
- Handling of common-area tasks and rebalancing attempts when capacity constraints prevent an initial allocation.
- Validation of generated schedules, persistence of planned tasks/shifts and automated tests covering allocation, capacity and scheduling scenarios.

**Justification (module of choice):**

- **Why chosen:** Daily cleaning of living units and common areas across multiple residences is the core operational problem of Campus++. Manual planning cannot reliably satisfy capacity, travel-time, fairness and multi-day constraints simultaneously.
- **Technical challenges:** The scheduler solves a multi-constraint combinatorial optimization problem: feasibility under shift capacity, minimization of travel time, fairness across residences over several days, deterministic batch execution at a cutoff, and rebalancing when no feasible initial allocation exists. It also integrates persistence, request lifecycle rules and rejection reasons.
- **Added value:** It removes manual planning work, produces feasible and balanced schedules, reduces travel time, gives students transparent request statuses and provides supervisors with reliable shift plans.
- **Why Major:** It is a substantial algorithmic subsystem with multiple interacting stages, domain rules, persistence, documentation and tests — well beyond a simple CRUD feature.

#### API Gateway (circuit breaker, rate limiting, routing and partner-key synchronization) — Major (2 points)

**Contributors:** `abafahmi`, `slaissam`

**Implementation:** The Go API Gateway (`api-gateway/`) sits behind Nginx as the central entry point to the backend services:

- **Configuration-driven routing:** routes and public routes are defined and validated from `config/routes.yaml` and `config/public_routes.yaml`, with upstream selection, prefix stripping and reverse proxying (`proxy/`).
- **Circuit breaker:** a per-upstream circuit breaker with Closed, Open and Half-Open states protects backend services from repeated failures; it handles RetryAfter responses, records failures and treats client cancellations/timeouts as neutral (`proxy/circuit_breaker.go`, `proxy/circuit_breaker_Transport.go`).
- **Rate limiting:** token-bucket rate limiting per campus and per Partner API key (`middleware/ratelimit.go`, `ratelimit/partner_ratelimit.go`), complemented by Nginx request limiting.
- **Partner-key synchronization:** a background poller periodically fetches the active keyset with ETag/`304 Not Modified` support, atomically swaps an in-memory snapshot and fails closed (`503`) when the snapshot is missing or stale (`partnerkeys/`).
- **Security and observability:** hash-based key lookup, sanitization of client-supplied tenant/internal headers, standardized Problem Details errors, structured request logging and Prometheus metrics.

**Justification (module of choice):**

- **Why chosen:** With multiple microservices and a public Partner API, cross-cutting concerns (routing, authentication edge validation, rate limiting, failure isolation and key distribution) need a single controlled enforcement point.
- **Technical challenges:** Maintaining a consistent in-memory keyset under concurrent requests, fail-closed behavior on cold start or stale snapshots, state-machine handling for per-upstream circuit breakers (including neutral errors on client cancellation), concurrent token-bucket limiting, and preventing tenant spoofing by stripping untrusted headers.
- **Added value:** The gateway prevents cascading failures, enforces security and rate limits at the edge, avoids per-request key lookups in backend services, and provides centralized observability for all traffic.
- **Why Major:** It is not a simple reverse proxy: it combines routing, resilience, distributed key synchronization, edge security and observability in an interconnected subsystem requiring real distributed-systems design.

#### Secure session and token lifecycle management — Minor (1 point)

**Contributors:** `abousfih`, `abafahmi`

**Implementation:**

- Short-lived JWT access tokens and refresh tokens stored in HttpOnly cookies with rotation.
- Refresh-token family tracking with reuse detection: reuse of a rotated token triggers revocation of the whole token family; revocation failures are surfaced instead of silently ignored.
- Session records include IP address, user agent, expiration and `last_used_at`.
- Configurable maximum number of sessions per user; a periodic worker cleans expired and revoked sessions.
- Users can list active sessions, revoke individual sessions and log out from all sessions.
- Registration requires email verification before activation; passwords are hashed with bcrypt.

**Justification (module of choice, Minor):**

- **Why chosen:** Secure authentication is mandatory, but a complete session lifecycle gives users control over their active sessions and limits the impact of stolen or reused refresh tokens.
- **Technical challenges:** Detecting refresh-token reuse reliably, propagating token-family revocation transactionally, enforcing session limits and cleaning up expired sessions without breaking active sessions.
- **Added value:** Better account security and transparency, reduced risk of session hijacking and clearer device/session management.
- **Why Minor:** It is a focused security extension of the Identity service rather than a standalone large subsystem.

#### Internal gRPC service communication (protobuf contracts, code generation, interceptors) — Minor (1 point)

**Contributor:** `ehamza`

**Implementation:**

- **Schema-first contract:** `services/identity/contracts/proto/identity/v1/internal.proto` defines the `identity.v1.InternalIdentityService` with two unary RPCs: `GetUser` and `LookupUserByEmail`, with strongly typed request/response messages.
- **Code generation:** `buf.yaml` enables `STANDARD` linting and `FILE` breaking-change detection; `buf.gen.yaml` generates Go message and gRPC stubs into `platform/go/gen`.
- **Server and client:** the Identity Service hosts the gRPC server (`services/identity/api/internal/grpcserver`) alongside its HTTP server, and the Housing Service calls it through a typed client (`services/housing/api/internal/client/identity.go`).
- **Interceptors:** shared gRPC helpers in `platform/go/grpcx` provide client-side internal-token propagation (`authorization: Bearer <token>`), server-side panic recovery, request ID propagation and constant-time internal-token validation, rejecting unauthenticated calls.
- **Error handling:** the client applies per-call deadlines/timeouts and maps gRPC status codes (`NotFound`, `InvalidArgument`, `Unauthenticated`, `Unavailable`, `DeadlineExceeded`) to domain errors.

**Justification (module of choice, Minor):**

- **Why chosen:** Housing needs identity data (user existence, gender, role, campus, status) without accessing the Identity database directly. A schema-first RPC contract keeps this internal boundary explicit and avoids exposing internal identity lookups as public HTTP endpoints.
- **Technical challenges:** Maintaining a versioned protobuf contract with code generation and linting, propagating internal authentication through gRPC metadata, validating tokens in constant time, mapping gRPC status codes to domain errors and enforcing call deadlines.
- **Added value:** Strongly typed and generated service-to-service contracts reduce drift between services, keep internal endpoints separate from the public API, and centralize authentication and observability concerns in reusable interceptors.
- **Why Minor:** It is a focused internal RPC layer with two unary RPCs rather than a large standalone subsystem, but it demonstrates real technical skill in schema-first contracts, code generation and secure service communication.

## Individual Contributions

### abousfih — Project Manager / Scrum Master (PM), Developer

- **Contributions:** Backend service development, cleaning scheduling and optimization algorithm, secure session and token lifecycle management, project coordination and progress tracking.
- **Modules:** Cleaning scheduling and optimization algorithm (Major custom), Secure session and token lifecycle management (Minor custom), Backend as microservices, Advanced permissions system, framework modules.
- **Challenges and solutions:**
  - **Challenge:** Designing a feasible cleaning schedule under shift capacity limits, task durations, travel time between buildings, fairness across residences and a rolling 7-day rule.
    **Solution:** Implemented alpha-share allocation, half-day local search, travel-aware packing, consolidation and global morning/afternoon balancing, with explicit rejection reasons and automated scheduler tests.
  - **Challenge:** Making refresh-token reuse detection reliable and keeping session management usable when tokens are stolen or sessions accumulate.
    **Solution:** Propagated token-family revocation errors instead of masking them, added periodic cleanup of expired/revoked sessions, configurable session limits, and session listing/revocation/logout-all endpoints.
  - **Challenge:** Coordinating a five-person team and keeping the work aligned with the subject requirements and deadlines.
    **Solution:** Used Jira task tracking, regular in-person meetings, and clear ownership per module and feature.

### ehamza — Technical Lead / Architect, Developer

- **Contributions:** Backend service development, Housing database schema and migrations, internal gRPC communication layer, architecture and technical reviews.
- **Modules:** Internal gRPC service communication (Minor custom), Backend as microservices, Advanced permissions system, Cleaning scheduling (co-contributor), framework modules.
- **Challenges and solutions:**
  - **Challenge:** Modeling a deeply relational housing domain (campuses, residences, buildings, floors, dorm units, stays, cleaning requests/shifts/tasks) while keeping the Housing database independent from Identity.
    **Solution:** Designed versioned up/down migrations with constraints and enums, kept one database per service, and used internal service calls instead of cross-database queries.
  - **Challenge:** Providing typed, authenticated internal communication from Housing to Identity without exposing internal user lookups publicly.
    **Solution:** Defined a schema-first protobuf contract, generated Go stubs with buf, added internal-token authentication, recovery and request-ID interceptors, and mapped gRPC status codes to domain errors with call deadlines.
  - **Challenge:** Maintaining architectural consistency and code quality across backend services and the API Gateway.
    **Solution:** Reviewed critical changes, enforced shared platform packages and documented technical decisions.

### abafahmi — Product Owner (PO), Developer

- **Contributions:** Identity database migrations, API Gateway implementation, Nginx configuration, Prometheus monitoring and metrics collection, Grafana dashboards, partner-key synchronization and gateway security.
- **Modules:** API Gateway (Major custom), Monitoring with Prometheus and Grafana, Backend as microservices, Advanced permissions system, Public API (gateway integration).
- **Challenges and solutions:**
  - **Challenge:** Protecting backend services from cascading failures while keeping partner API key validation consistent and resistant to tenant spoofing.
    **Solution:** Implemented a per-upstream circuit breaker (Closed/Open/Half-Open), in-memory keyset snapshots refreshed with ETag polling and atomic swaps, fail-closed behavior on missing/stale snapshots, header sanitization, and per-key rate limiting.
  - **Challenge:** Modeling Identity data and user administration correctly across roles, account statuses and migrations.
    **Solution:** Added controlled schema migrations with constraints and role checks, and integrated Identity data with the admin user management flows.
  - **Challenge:** Observing the health and performance of multiple containers and services from one place.
    **Solution:** Configured Prometheus scraping with exporters (cAdvisor, Nginx, PostgreSQL), custom alert rules for availability and gateway latency/5xx, a provisioned Grafana dashboard and secured Grafana access.

### slaissam — Developer

- **Contributions:** Application containerization, microservices infrastructure and integration, Public API implementation, health checks, status page, backup and disaster-recovery tooling.
- **Modules:** Public API (Major), Backend as microservices, Health check/status/backups/DR (Minor), API Gateway (co-contributor).
- **Challenges and solutions:**
  - **Challenge:** Exposing a secure external Partner API without leaking internal authentication, tenant headers or service internals.
    **Solution:** Routed partner traffic through the API Gateway with `X-API-Key` validation, hashed key snapshots, per-key rate limiting, internal header stripping, versioned public OpenAPI contracts, Postman collection and testing guides.
  - **Challenge:** Running a multi-service stack reproducibly with proper dependencies, networking, persistence and startup order.
    **Solution:** Containerized all services with Docker Compose profiles, dedicated networks, health checks, persistent volumes and single-command Makefile workflows.
  - **Challenge:** Protecting persistent data and providing a recoverable failure path.
    **Solution:** Implemented daily custom-format PostgreSQL backups, retention rules, SHA-256 checksums, restore scripts, Gatus status monitoring and a documented disaster-recovery runbook.

### kbouarfa — Developer

- **Contributions:** Frontend application development, reusable UI components and design system, shared TypeScript API client integration, admin interface, responsive design and user experience.
- **Modules:** Custom design system, Advanced search with filters/sorting/pagination, Advanced permissions system (admin UI), framework modules.
- **Challenges and solutions:**
  - **Challenge:** Keeping frontend data types and API calls aligned with backend contracts while handling API errors consistently.
    **Solution:** Used the shared TypeScript API client with OpenAPI-generated types, centralized API error handling (Problem Details), and typed form validation with React Hook Form and Zod.
  - **Challenge:** Providing a consistent, accessible interface across multiple roles, themes and screen sizes.
    **Solution:** Built a design system with centralized Style Dictionary tokens, more than 10 reusable components, light/dark themes, responsive layouts and accessible UI primitives.
  - **Challenge:** Supporting complex management workflows (admin user search, filters, sorting, pagination and role-specific actions).
    **Solution:** Integrated filter bars and sortable/paginated admin lists, role-specific dashboards, and an admin console restricted to administrators.

## Project Structure

The repository is organized into frontend, backend services, shared platform packages, infrastructure and documentation.

```text
campusplusplus/
├── api-gateway/
│   ├── cmd/
│   ├── config/
│   └── internal/
│
├── frontend/
│   ├── public/
│   └── src/
│
├── services/
│   ├── identity/
│   │   └── api/
│   └── housing/
│       ├── api/
│       └── contracts/
│
├── platform/
│   ├── go/
│   └── ts/
│
├── infra/
│   ├── backup/
│   ├── compose/
│   └── postman/
│
├── docs/
│   ├── adr/
│   ├── dbml/
│   ├── design/
│   ├── frontend/
│   ├── nginxAndApiGateway/
│   ├── promuthuseAndGrafana/
│   ├── proposals/
│   └── svg/
│
├── tools/
│   ├── demo/
│   ├── docs/
│   └── e2e/
│
├── go.work
├── package.json
└── pnpm-workspace.yaml
```

## Instructions

### Prerequisites

Before running Campus++, install:

- Docker.
- Docker Compose.
- GNU Make.
- OpenSSL.

For development directly on the host machine, you will also need:

- Node.js 24.
- pnpm 11.
- Go 1.26.

### 1. Clone the Repository

```bash
git clone https://github.com/transcandence/campusplusplus.git
cd campusplusplus
```

### 2. Prepare Environment Files

Create missing environment files from the provided templates:

```bash
make env
```

This command creates missing `.env` files without overwriting existing ones.

Validate the required environment variables:

```bash
make env-check
```

The environment configuration is split across the infrastructure and backend services.

| Environment file | Required variables |
|---|---|
| `infra/compose/.env` | `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_PORT` |
| `api-gateway/.env` | `IDENTITY_URL`, `HOUSING_URL`, `JWT_PUBLIC_KEY_PATH` |
| `services/identity/api/.env` | `DATABASE_URL`, `JWT_PRIVATE_KEY_PATH`, `JWT_PUBLIC_KEY_PATH` |
| `services/housing/api/.env` | `DATABASE_URL` |

Make sure all required values and referenced secret files are available before starting the services.

### 3. Generate Development Secrets

Generate development JWT keys, internal tokens and Nginx certificates:

```bash
make secrets
```

Validate the generated secret files:

```bash
make secrets-check
```

<<<<<<< HEAD
The following modules describe implementations that may correspond to the ft_transcendence subject's modules of choice. Final module names, eligibility and points must be checked against the official subject version.

### Major Module Candidates

#### Cleaning Scheduling and Optimization Algorithm

**Proposed points:** 2

**Contributor:** `abousfih`

Campus++ implements an automated cleaning scheduling algorithm in the Housing Service.

The scheduler organizes cleaning requests into operational shifts while considering available resources and operational constraints.

Its implementation includes:

- Allocation of cleaning requests to morning and afternoon shifts.
- Capacity constraints for each shift.
- Cleaning duration and travel-time calculations.
- Handling of common-area cleaning tasks.
- Rebalancing attempts when capacity constraints prevent an initial allocation.
- Validation of generated schedules.

The scheduler includes automated tests covering allocation, capacity and scheduling scenarios.

#### Public API

**Points:** To verify

**Contributor:** `slaissam`

Campus++ includes a Public API implementation that exposes backend functionality to external consumers.

The API is part of the backend service architecture.

<!-- TODO: Document the public endpoints, authentication requirements, API documentation and compliance with the official module criteria. -->

### Minor Module Candidates

#### Custom Design System

**Proposed points:** 1

**Contributor:** `kbouarfa`

Campus++ uses a custom design system with centralized design tokens, theme variables and reusable UI components.

The frontend includes reusable components such as:

- Avatar.
- Form fields.
- Logo.
- Password input.
- Select components.
- Status badges.
- Other shared interface primitives.

The design system also includes typography, colors, spacing, border radii and light/dark theme variables.

#### Frontend Framework

**Proposed points:** 1

**Contributor:** `kbouarfa`

The frontend is developed using Next.js, React and TypeScript.

Next.js provides the application framework and routing, while React is used to build reusable interface components and interactive pages.

#### Backend Framework

**Proposed points:** 1

**Contributors:** `abousfih`, `ehamza`

The backend services use Go and Gin to implement HTTP APIs.

The backend is separated into Identity and Housing services, with an API Gateway handling request routing and authentication-related gateway responsibilities.

<!-- TODO: Verify the exact module criteria and points against the official subject. -->

## Individual Contributions

### abousfih

- Backend service development.
- Cleaning scheduling algorithm implementation.

### ehamza

- Backend service development.
- Housing database migrations.

### abafahmi

- Identity database migrations.
- API Gateway implementation.
- Nginx configuration.
- Prometheus monitoring and metrics collection.
- Grafana monitoring dashboards.

### slaissam

- Application containerization.
- Microservices infrastructure and integration.
- Public API implementation.

### kbouarfa

- Frontend application development.
- Application pages and reusable UI components.
- Shared TypeScript API client implementation.
- Frontend integration with backend APIs.
- Responsive design and user experience.

## Project Structure

The repository is organized into frontend, backend services, shared platform packages, infrastructure and documentation.

```text
campus++/
├── api-gateway/
│   ├── cmd/
│   ├── config/
│   └── internal/
│
├── frontend/
│   ├── public/
│   └── src/
│
├── services/
│   ├── identity/
│   │   └── api/
│   └── housing/
│       ├── api/
│       └── contracts/
│
├── platform/
│   ├── go/
│   └── ts/
│
├── infra/
│   ├── backup/
│   ├── compose/
│   └── postman/
│
├── docs/
│   ├── adr/
│   ├── dbml/
│   ├── design/
│   ├── frontend/
│   ├── nginxAndApiGateway/
│   ├── promuthuseAndGrafana/
│   ├── proposals/
│   └── svg/
│
├── tools/
│   ├── demo/
│   ├── docs/
│   └── e2e/
│
├── go.work
├── package.json
└── pnpm-workspace.yaml
```

## Instructions

### Prerequisites

Before running Campus++, install:

- Docker.
- Docker Compose.
- GNU Make.
- OpenSSL.

For development directly on the host machine, you will also need:

- Node.js 24.
- pnpm 11.
- Go 1.26.

### 1. Clone the Repository

```bash
git clone <repository-url>
cd campus++
```

### 2. Prepare Environment Files

Create missing environment files from the provided templates:

```bash
make env
```

This command creates missing `.env` files without overwriting existing ones.

Validate the required environment variables:

```bash
make env-check
```

The environment configuration is split across the infrastructure and backend services.

| Environment file | Required variables |
|---|---|
| `infra/compose/.env` | `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_PORT` |
| `api-gateway/.env` | `IDENTITY_URL`, `HOUSING_URL`, `JWT_PUBLIC_KEY_PATH` |
| `services/identity/api/.env` | `DATABASE_URL`, `JWT_PRIVATE_KEY_PATH`, `JWT_PUBLIC_KEY_PATH` |
| `services/housing/api/.env` | `DATABASE_URL` |

Make sure all required values and referenced secret files are available before starting the services.

### 3. Generate Development Secrets

Generate development JWT keys, internal tokens and Nginx certificates:

```bash
make secrets
```

Validate the generated secret files:

```bash
make secrets-check
```

These commands prepare local development secrets. Do not use development secrets in a production environment.

### 4. Build and Start the Application

Build and start the development environment:

```bash
make dev-up build=1
```

Check running services:

```bash
make ps profile=all
```

### 5. Access the Application

| Service | URL |
|---|---|
| Campus++ Frontend | `https://localhost` |
| Grafana | `http://localhost:3001` |
| Prometheus | `http://localhost:9090` |
| Gatus | `http://localhost:3002` |
| Mailpit Web UI | `http://localhost:8025` |

The frontend is served through Nginx. Port 80 redirects to HTTPS on port 443.

The local HTTPS certificate is self-signed, so your browser may ask you to accept the certificate.

Mailpit is used in the development environment to inspect emails generated by the application.

### 6. Stop the Application

Stop the development environment:

```bash
make dev-down
```

=======
These commands prepare local development secrets. Do not use development secrets in a production environment.

### 4. Build and Start the Application

Build and start the development environment:

```bash
make dev-up build=1
```

Check running services:

```bash
make ps profile=all
```

### 5. Access the Application

| Service | URL |
|---|---|
| Campus++ Frontend | `https://localhost` |
| Grafana | `http://localhost:3001` |
| Prometheus | `http://localhost:9090` |
| Gatus | `http://localhost:3002` |
| Mailpit Web UI | `http://localhost:8025` |

The frontend is served through Nginx. Port 80 redirects to HTTPS on port 443.

The local HTTPS certificate is self-signed, so your browser may ask you to accept the certificate.

Mailpit is used in the development environment to inspect emails generated by the application.

### 6. Stop the Application

Stop the development environment:

```bash
make dev-down
```

>>>>>>> origin/dev
To remove persistent Docker volumes as well:

```bash
make dev-down volumes=1
```

**Warning:** Removing volumes deletes persistent data, including local database data. Use this only when you intentionally want to reset the development environment.

### Useful Make Commands

| Command | Description |
|---|---|
| `make help` | Display available Make targets |
| `make env` | Create missing environment files |
| `make env-check` | Validate environment variables |
| `make secrets` | Generate development secrets |
| `make secrets-check` | Validate secret files |
| `make build` | Build project services |
| `make up` | Start the application |
| `make dev-up` | Start the development environment |
| `make dev-down` | Stop the development environment |
| `make ps profile=all` | Display running services |
| `make test target=all` | Run the project test suite |
| `make gen target=all` | Run supported code-generation tasks |

For the complete list of supported targets and options:

```bash
make help
```

## Development and Testing

### Frontend Development

The frontend is located in `frontend/`.

Install dependencies from the repository root:

```bash
pnpm install
```

Start the frontend development server:

```bash
pnpm --filter ./frontend dev
```

Run frontend linting:

```bash
pnpm --filter ./frontend lint
```

Run frontend tests:

```bash
pnpm --filter ./frontend test
```

Build the frontend:

```bash
pnpm --filter ./frontend build
```

### Backend Development

The Go workspace contains the backend modules:

```text
./api-gateway
./platform/go
./services/housing/api
./services/identity/api
```

The Go services can be tested through the root Makefile:

```bash
make test target=all
```

Individual service and test targets can be selected through the Makefile.

### Code Generation

Campus++ uses OpenAPI specifications to generate API types and code.

Generate the TypeScript API client types:

```bash
pnpm gen
```

Generate supported Go, TypeScript and Protocol Buffer code:

```bash
make gen target=all
```

Consult `make help` for service-specific generation options.

### Database Migrations

Database migrations are managed independently by the Identity and Housing services using `golang-migrate`.

Use the migration targets exposed by the Makefile to apply or inspect migrations.

## API Documentation

Campus++ maintains OpenAPI specifications for its backend services.

### Identity API

```text
services/identity/contracts/openapi.yaml
```

### Housing API

```text
services/housing/contracts/openapi.yaml
```

These specifications describe the API contracts and are used for code generation.

### Generate API Documentation

Build the API documentation:

```bash
make docs mode=build
```

Serve the generated documentation:

```bash
make docs mode=serve
```

The documentation tooling supports including or excluding internal API endpoints.

## Resources

The following documentation was useful during development:

- [Next.js Documentation](https://nextjs.org/docs)
- [React Documentation](https://react.dev/)
- [TypeScript Documentation](https://www.typescriptlang.org/docs/)
- [Go Documentation](https://go.dev/doc/)
- [Gin Documentation](https://gin-gonic.com/docs/)
- [PostgreSQL Documentation](https://www.postgresql.org/docs/)
- [Docker Documentation](https://docs.docker.com/)
- [OpenAPI Specification](https://spec.openapis.org/oas/latest.html)
- [gRPC Documentation](https://grpc.io/docs/)
- [Prometheus Documentation](https://prometheus.io/docs/)
- [Grafana Documentation](https://grafana.com/docs/)

<<<<<<< HEAD
=======
### AI Usage

Artificial Intelligence tools were used during the project as development assistants for:

- Clarifying library usage.
- Understanding error messages and identifying edge cases in API contracts and frontend forms.
- Drafting and structuring parts of the README and technical documentation.
- Suggesting test scenarios and edge cases.

AI-generated output was reviewed, adapted, tested and understood by the team before being committed. AI tools were not used to replace core architectural decisions or to generate complete features without review.

**Tools used:** LLM-based AI coding assistants.

>>>>>>> origin/dev
## Limitations and Future Improvements

Potential areas for future development include:

- Expanding automated integration and end-to-end test coverage.
- Improving operational monitoring and alert notification delivery.
- Adding off-site backup storage.
- Expanding API documentation and examples for external consumers.
- Improving deployment automation and production infrastructure.
- Continuing to improve frontend accessibility and usability.

## License

<<<<<<< HEAD
<!-- TODO: Add the project's license or state that it is currently unlicensed, according to the team's decision. -->
=======
This project is licensed under the MIT License — see [LICENSE](LICENSE).
>>>>>>> origin/dev

## Credits

Developed as part of the 42 curriculum by:

- `abousfih`
- `abafahmi`
- `slaissam`
- `ehamza`
- `kbouarfa`

