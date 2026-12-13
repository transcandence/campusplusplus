# Authentication and Route Redirection

**Location:** `src/hooks/use-auth-redirect.ts`

## Purpose

`useAuthRedirect` is a reusable React hook that handles navigation based on authentication status and worker roles.

It prevents users from accessing pages that require authentication or a specific worker role.

## Configuration Options

| Option | Description |
|---|---|
| `whenAuthenticated` | Destination for authenticated users. |
| `whenUnauthenticated` | Destination for unauthenticated users. |
| `requiredWorkerRole` | Worker role required to access the page. |
| `whenUnauthorized` | Destination for authenticated users without the required role. |

## Redirection Flow

### 1. Wait for Authentication

The hook first checks `isLoading`.

If authentication is still being initialized, it waits before making any navigation decision.

### 2. Check Authentication

If the user is not authenticated:

- If `whenUnauthenticated` is provided, redirect to that route.
- Otherwise, do not perform a redirect.

### 3. Check Worker Permissions

If `requiredWorkerRole` is provided, the hook checks:

- Whether the user's general role is `worker`.
- Whether the user's `workerRole` matches the required role.

If either condition fails, the user is unauthorized.

If `whenUnauthorized` is provided, redirect the user to that route.

### 4. Handle Authenticated Users

If the user is authenticated and passes the required role check, redirect to `whenAuthenticated` if it is provided.

All redirects use `router.replace()`.

## Return Values

The hook returns:

| Property | Description |
|---|---|
| `isLoading` | Indicates whether authentication is still initializing. |
| `isAuthenticated` | Indicates whether a user is authenticated. |
| `shouldWait` | Indicates whether the page should wait before rendering its content. |

### Understanding `shouldWait`

The hook tells the page when it should temporarily hide its content:

- Authentication is still loading.
- An unauthenticated user is being redirected.
- An authenticated user is being redirected.
- An unauthorized user is being redirected.

This helps prevent protected page content from appearing while navigation is taking place.

## Usage Examples

### Redirect Authenticated Users Away from Login

```ts
useAuthRedirect({
  whenAuthenticated: "/profile",
});
```

### Protect a Page from Unauthenticated Users

```ts
useAuthRedirect({
  whenUnauthenticated: "/login",
});
```

### Restrict Access to a Specific Worker Role

```ts
useAuthRedirect({
  whenUnauthenticated: "/login",
  requiredWorkerRole: "housing_manager",
  whenUnauthorized: "/profile",
});
```

## Important

`useAuthRedirect` handles client-side navigation based on the authentication state provided by `AuthProvider`.

It does not independently authenticate users or verify permissions with the backend.