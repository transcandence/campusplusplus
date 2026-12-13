# Campus++ Frontend

The frontend of **Campus++**, a campus accommodation management platform built with Next.js and React.

It provides interfaces for authentication, student profiles, housing management, and cleaning requests.

## Tech Stack

- **Next.js 16** – React framework and application routing.
- **React 19** – UI components and interactivity.
- **TypeScript** – Type safety.
- **CSS Modules** – Component-level styling.
- **Lucide React** – Icons.
- **Zod** – Form validation.
- **Style Dictionary** – Design token generation.
- **pnpm** – Package management.

## Project Structure

```text
frontend/
├── public/          # Static assets
├── src/
│   ├── app/         # Pages and layouts
│   │   ├── (auth)/  # Login and registration
│   │   ├── (main)/  # Main application pages
│   │   └── (profiles)/ # Role-specific pages
│   ├── components/  # Reusable UI components
│   ├── hooks/       # Custom React hooks
│   ├── lib/         # API, authentication and validation
│   ├── providers/   # React context providers
│   └── styles/      # Generated styles and tokens
├── Dockerfile
├── package.json
└── style-dictionary.config.mjs
```

## Getting Started

### Prerequisites

- Node.js
- pnpm
- Campus++ backend services

### Install Dependencies

From the repository root:

```bash
pnpm install
```

### Environment Variables

Create a `.env.local` file inside `frontend/`:

```env
NEXT_PUBLIC_API_URL=https://localhost/api/v1
```

### Start Development Server

From the repository root:

```bash
pnpm --filter frontend dev
```

Open [http://localhost:3000](http://localhost:3000).

## Available Commands

Run these commands from the repository root.

| Command | Description |
|---|---|
| `pnpm --filter frontend dev` | Start development server |
| `pnpm --filter frontend build` | Build for production |
| `pnpm --filter frontend start` | Start production server |
| `pnpm --filter frontend lint` | Run ESLint |
| `pnpm --filter frontend exec tsc --noEmit` | Check TypeScript |
| `pnpm --filter frontend tokens:build` | Generate CSS design tokens |

## Design Tokens

Design tokens are defined in:

```text
docs/design/tokens.json
```

Style Dictionary processes these tokens using:

```text
frontend/style-dictionary.config.mjs
```

Generated CSS variables are stored in:

```text
frontend/src/styles/generated/tokens.css
```

To regenerate the CSS variables:

```bash
pnpm --filter frontend tokens:build
```

The generated tokens include shared design values such as colors, typography, spacing, and light/dark themes.

**Do not edit `tokens.css` manually.** Update the source JSON and regenerate the file instead.

## API Integration

The frontend uses the shared API client package:

```text
platform/ts/api-client
```

Authentication and API configuration are handled in:

```text
src/lib/auth/
src/providers/auth-provider.tsx
```

## Pages and Features

| Page | Route | Description |
|---|---|---|
| Home | `/` | Landing page introducing Campus++ and its features. |
| Login | `/login` | Allows existing users to sign in. |
| Register | `/register` | Allows new users to create an account. |
| Student Profile | `/profile` | Displays and manages the student's profile information. |
| Cleaning Request | `/cleaning/request` | Allows students to submit cleaning requests. |
| Cleaning Requests | `/cleaning/requests` | Displays cleaning requests and their status. |
| Housekeeper | `/housekeeper` | Housekeeper interface for managing cleaning tasks. |
| Housekeeper Supervisor | `/housekeepersupervisor` | Supervisor interface for overseeing cleaning operations. |
| Housing Manager | `/housingmanager` | Housing management interface. |
| Housing Operator | `/housingoperator` | Housing operator interface. |
| Privacy Policy | `/privacy` | Explains how user information is collected and handled. |
| Terms and Conditions | `/terms` | Describes the terms governing the use of Campus++. |

### Shared Components

- **Authentication:** Login and registration forms, authentication header, and theme switcher.
- **Home:** Landing page sections and introductory content.
- **UI Components:** Reusable form fields, password inputs, avatars, logos, select fields, and status badges.
- **Legal:** Shared layout for legal information pages.

### Authentication and API

- **Auth Provider:** Manages authentication state across the application.
- **Auth Hook:** Handles redirects based on authentication status.
- **API Client:** Communicates with Campus++ backend services.
- **Validation:** Defines login and registration form validation rules.


## Documentation

Detailed documentation for the frontend is available in the following files:

### Authentication
- [Auth Provider](auth-provider.md) — Authentication state and session management.
- [Auth Redirect](auth-redirect.md) — Authentication-based and role-based navigation.
- [Login](login.md) — Login page and sign-in flow.
- [Register](register.md) — Registration page and account creation flow.

### User Profiles and Housing Management
- [Student Profile](student-profile.md) — Student profile information and accommodation management.
- [Housing Manager](manager.md) — Residence, accommodation, and student stay management.
- [Housing Operator](housing-operator.md) — Student lookup, stay information, check-in, and check-out.
- [Housekeeper Supervisor](housekeeper-supervisor.md) — Housekeeper lookup and cleaning shift assignments.

### Technical Concepts
- [Next.js](next-js.md) — Next.js concepts used in the frontend.
- [React](react.md) — React concepts, components, hooks, and rendering.