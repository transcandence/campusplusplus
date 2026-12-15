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

Campus++ was developed by five students from the 42 curriculum.

| Login | Main contributions |
|---|---|
| `abousfih` | Backend development and cleaning scheduling algorithm |
| `ehamza` | Backend development and Housing database migrations |
| `abafahmi` | Grafana, Prometheus, API Gateway, Nginx and Identity database migrations |
| `slaissam` | Containerization, microservices and Public API |
| `kbouarfa` | Frontend development and shared TypeScript API client |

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
- HTTP/2 is enabled.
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

Backups are stored in local persistent storage. Off-site backup storage is not currently documented as part of the project.

## Features List

| Area | Features |
|---|---|
| Authentication | Registration, email verification, login, token refresh and logout |
| Sessions | Session listing, individual revocation and logout-all |
| Student | Profile management, accommodation information and cleaning requests |
| Housing Manager | Student lookup, residence and unit selection, accommodation assignment |
| Housing Operator | Housing operations and accommodation management |
| Housekeeper Supervisor | Cleaning shifts and housekeeper assignments |
| Housekeeper | Assigned shifts, cleaning tasks and task status updates |
| Administrator | User management and administrative operations |
| Scheduling | Automated cleaning request allocation and capacity handling |
| Monitoring | Prometheus, Grafana, exporters and health checks |
| Infrastructure | Docker Compose, Nginx and PostgreSQL backups |

## Modules of Choice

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

PostgreSQL runs with one bootstrap admin role (`POSTGRES_USER`, used by compose volume setup, backup and restore) and one dedicated owner/role per service database: `POSTGRES_IDENTITY_USER` owns `campus_identity`, and `POSTGRES_HOUSING_USER` owns `campus_housing`. The service `DATABASE_URL`s use those per-database roles.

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

## Limitations and Future Improvements

Potential areas for future development include:

- Expanding automated integration and end-to-end test coverage.
- Improving operational monitoring and alert notification delivery.
- Adding off-site backup storage.
- Expanding API documentation and examples for external consumers.
- Improving deployment automation and production infrastructure.
- Continuing to improve frontend accessibility and usability.

## License

<!-- TODO: Add the project's license or state that it is currently unlicensed, according to the team's decision. -->

## Credits

Developed as part of the 42 curriculum by:

- `abousfih`
- `abafahmi`
- `slaissam`
- `ehamza`
- `kbouarfa`

