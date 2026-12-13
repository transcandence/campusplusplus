# Housing Operator Page

## Purpose

The Housing Operator page allows authorized housing operators to find students, view their accommodation information, and manage their check-in and check-out.

**Route:** `/housingoperator`

## Files

| File | Responsibility |
|---|---|
| `page.tsx` | Handles access control, student lookup, stay retrieval, check-in, and check-out. |
| `page.module.css` | Styles the dashboard, information cards, and messages. |

## Housing Operator Flow

### 1. Page initialization and access control

When a visitor opens `/housingoperator`:

1. `useAuthRedirect()` checks the authentication state.
2. If the visitor is not authenticated, they are redirected to `/login?returnTo=%2Fhousingoperator`.
3. The visitor must have the `housing_operator` worker role.
4. If the visitor does not have the required role, they are redirected to `/profile`.
5. While access is being checked, the page renders nothing.

See [Authentication Redirection](../../../docs/authentication/auth-redirection.md) for details.

### 2. Find a student

The operator enters a student's email and clicks **Find student**.

The `findStudent()` function:

1. Clears previous student information, stay information, and messages.
2. Checks that an email was entered.
3. Calls `housingApi.lookupHousingUser()` with the entered email.
4. Checks that the returned user:
   - Has the `student` role.
   - Has an `active` status.
5. Stores the student information.
6. Retrieves the student's stays using `housingApi.listStays()`.

If the lookup fails or the user does not meet the requirements, an error message is displayed.

### 3. Retrieve stay information

After finding the student, the page searches their stays for one with either:

- `planned` status.
- `active` status.

It selects the first matching stay and stores it in the `stay` state.

The page displays:

- Start date.
- End date.
- Stay status.
- Creation date.
- Check-in date and time.
- Check-out date and time.

If no planned or active stay exists, the page displays a message explaining that no such stay was found.

If retrieving the stay fails, a separate stay error message is displayed.

### 4. Check in a student

If the retrieved stay has `planned` status, the page displays the **Check in** button.

When the operator clicks it, `handleStayAction()` calls:

```ts
await housingApi.checkInStay(stay.id);
```

While the request is running, the button displays **Checking in...** and is disabled.

On success, the returned stay replaces the previous stay in the state.

The updated status and check-in information are then displayed.

### 5. Check out a student

If the retrieved stay has `active` status, the page displays the **Check out** button.

When the operator clicks it, the same `handleStayAction()` function calls:

```ts
await housingApi.checkOutStay(stay.id);
```

While the request is running, the button displays **Checking out...** and is disabled.

On success, the returned stay replaces the previous stay in the state.

The updated status and check-out information are then displayed.

### 6. Handle errors

The page uses `getApiErrorMessage()` to convert API errors into readable messages.

It manages separate errors for:

| State | Purpose |
|---|---|
| `error` | Student lookup failures. |
| `stayError` | Stay retrieval failures. |
| `actionError` | Check-in or check-out failures. |

A success message state is also available, although the current implementation does not set it during check-in or check-out.

## Loading States

| State | Purpose |
|---|---|
| `loading` | Finding a student. |
| `stayLoading` | Retrieving the student's stay. |
| `actionLoading` | Performing check-in or check-out. |

## Related Components and Services

| Component / Service | Responsibility |
|---|---|
| `useAuthRedirect` | Checks authentication and the required worker role. |
| `housingApi.lookupHousingUser()` | Finds a student using their email. |
| `housingApi.listStays()` | Retrieves the student's stays. |
| `housingApi.checkInStay()` | Checks in a student. |
| `housingApi.checkOutStay()` | Checks out a student. |
| `getApiErrorMessage()` | Converts API errors into readable messages. |

## Important Notes

- Only authenticated users with the `housing_operator` worker role can access this page.
- Only active student accounts can be processed.
- The page displays only the first stay with `planned` or `active` status.
- A planned stay can be checked in.
- An active stay can be checked out.
- The page updates the displayed stay using the response returned by the API.
- The page does not create or cancel stays; those operations belong to the Housing Manager workflow.