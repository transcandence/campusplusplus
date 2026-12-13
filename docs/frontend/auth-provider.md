# AuthProvider

**Location:** `src/providers/auth-provider.tsx`

## Purpose

`AuthProvider` manages the application's shared authentication state and provides authentication operations to components throughout the application.

It uses React Context to make authentication information available without passing props through multiple component levels.

## Authentication State

| Property | Description |
|---|---|
| `user` | Currently authenticated user's information, or `null`. |
| `isAuthenticated` | Indicates whether a user is authenticated. |
| `isLoading` | Indicates whether initial authentication checking is in progress. |

Authentication is determined by:

```ts
isAuthenticated: user !== null
```

## Initialization Flow

When the provider mounts:

1. Initialize `user` as `null`.
2. Set `isLoading` to `true`.
3. Check for an existing access token using `getAccessToken()`.
4. If no access token exists, attempt to refresh the session using `refreshSessionOnce()`.
5. Request the current user's information using `identityApi.getMe()`.
6. Store the returned user using `setUser()`.
7. If an error occurs, clear tokens and reset the user to `null`.
8. Set `isLoading` to `false`.

### Session Refresh

`refreshSessionOnce()` manages refresh requests through a shared promise.

This prevents multiple simultaneous calls from triggering separate refresh operations while an existing refresh is in progress.

## Authentication Operations

### Login

`login(credentials)`

1. Sends credentials through `identityApi.login()`.
2. Retrieves the authenticated user's information using `identityApi.getMe()`.
3. Updates the shared user state.
4. Returns the authenticated user.

If an error occurs, the user state is reset and the error is rethrown.

### Logout

`logout()`

1. Calls `identityApi.logout()`.
2. Resets the local user state in the `finally` block.

### Logout All

`logoutAll()`

1. Calls `identityApi.logoutAll()`.
2. Resets the local user state in the `finally` block.

### Update User

`updateUser(user)`

Updates the current user information in the shared authentication state.

This uses React's `setUser` function.

## Using Authentication

Components access authentication through the `useAuth()` hook:

```ts
const {
  user,
  isAuthenticated,
  isLoading,
  login,
  logout,
  updateUser,
  logoutAll,
} = useAuth();
```

The hook throws an error if used outside `AuthProvider`.

## Application Integration

`AuthProvider` wraps the application through the root layout, making authentication state available to its child components.