# Student Profile Page

## Purpose

The profile page allows authenticated students to view and update their personal information, check their accommodation details, and access cleaning services.

**Route:** `/profile`

## Files

| File | Responsibility |
|---|---|
| `page.tsx` | Checks authentication and displays the profile page. |
| `student-profile.tsx` | Handles profile information, editing, accommodation, and cleaning navigation. |
| `page.module.css` | Styles the page layout. |
| `student-profile.module.css` | Styles the profile content. |

## Profile Flow

### 1. Page initialization

When a visitor opens `/profile`:

1. `ProfilePage` calls `useAuthRedirect()`.
2. The hook checks the authentication state.
3. While authentication is loading, the page waits.
4. If the visitor is not authenticated, they are redirected to `/login`.
5. Otherwise, `StudentProfile` is rendered.

See [Authentication Redirection](../../../docs/authentication/auth-redirection.md) for details.

### 2. Load student information

`StudentProfile` gets the current user from `useAuth()`.

The profile uses the authenticated user's information to display:

- Full name.
- Email.
- Account status.
- Affiliation.
- Campus.

If the authentication state is still loading, a loading indicator is displayed.

If there is no authenticated user, the component renders nothing.

If the user is not a student, an **Access Denied** message is displayed with a button to return to the appropriate dashboard.

### 3. Load accommodation details

When authentication has finished and the current user is a student, a `useEffect` calls:

```ts
await housingApi.getMyStay();
```

The result is stored in the `stay` state.

The page handles three possible outcomes:

| Result | Display |
|---|---|
| Request is loading | Loading accommodation message. |
| API returns `404` | No accommodation yet. |
| Other error | Failed to load accommodation. |
| Request succeeds | Accommodation details. |

When accommodation data is available, the page displays:

- Unit ID.
- Start date.
- End date.
- Accommodation status.

The effect also uses a cancellation flag to prevent state updates if the component is no longer active.

### 4. Edit personal information

When the student clicks **Edit Profile**:

1. `handleEdit()` copies the current user information into `formData`.
2. The editing state becomes `true`.
3. The edit form replaces the read-only information display.

The editable fields are:

- Full name.
- Email address.
- Phone number.
- Gender.

The student can modify these values using the form inputs.

`handleChange()` updates the corresponding field in `formData` whenever an input changes.

### 5. Cancel editing

When the student clicks **Cancel**:

- Editing is disabled.
- The edit form disappears.
- The read-only profile information is displayed again.
- The save error message is cleared.

No API request is made.

### 6. Save profile changes

When the student clicks **Save Changes**, `handleSave()`:

1. Trims the full name, email, and phone number.
2. Checks that full name and email are not empty.
3. Checks that the phone number does not exceed 20 characters.
4. Sets the saving state and clears previous messages.
5. Sends the update request:

```ts
await identityApi.updateMe({
  fullName,
  email,
  ...(phone ? { phone } : {}),
  ...(formData.gender ? { gender: formData.gender } : {}),
});
```

Optional phone and gender fields are included only when they have values.

**On success:**

- The returned user is passed to `updateUser()`.
- The shared authentication state is updated.
- Editing is closed.
- A success message is displayed.

**On failure:**

- An error message is displayed.
- The student remains in editing mode so they can correct the information.

The saving state is reset in the `finally` block.

### 7. Access cleaning services

The profile provides two navigation options:

| Section | Action | Destination |
|---|---|---|
| Cleaning assistance | Submit a Cleaning Request | `/cleaning/request` |
| My Cleaning Requests | View My Requests | `/cleaning/requests` |

These buttons use `router.push()` to navigate to the corresponding pages.

## Related Components and Services

| Component / Service | Responsibility |
|---|---|
| `useAuthRedirect` | Redirects unauthenticated visitors to login. |
| `useAuth` | Provides the current authenticated user and loading state. |
| `updateUser` | Updates the user in the shared authentication state. |
| `identityApi.updateMe()` | Sends profile information updates. |
| `housingApi.getMyStay()` | Fetches the student's accommodation details. |
| `Avatar` | Displays the profile avatar. |
| `StatusBadge` | Displays the student's account status. |
| `ApiError` | Allows accommodation errors to be identified by HTTP status. |

## Important Notes

- The profile page is intended for student accounts.
- The profile information comes from the shared authentication state; the component does not call `identityApi.getMe()` again.
- Accommodation information is fetched separately through the housing API.
- Updating the profile updates the shared user state through `updateUser()`.
- The cleaning buttons only navigate to their respective pages; they do not submit cleaning requests directly.