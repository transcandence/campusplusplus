# Login Page

**Route:** `/login`

Allows existing Campus++ users to authenticate and access their respective dashboards.

## Files

- `page.tsx` – Checks authentication state and redirects authenticated users based on their role.
- `login-form.tsx` – Handles user input, validation, login submission, and error messages.
- `page.module.css` – Styles the login page layout and card.
- `login-form.module.css` – Styles the login form and its states.

## User Flow

### 1. Open Login Page

When the user visits `/login`, the page reads the authentication state from `AuthProvider`:

- `isLoading`: Whether authentication is still being initialized.
- `isAuthenticated`: Whether the user is authenticated.
- `user`: The authenticated user's information.

If authentication is still loading or the user is already authenticated, the login form is not displayed.

### 2. Enter Credentials

The user provides:
- Email
- Password

The password field uses the reusable `PasswordInput` component.

### 3. Validate Form

When the user submits the form:

1. Prevent the browser's default form submission.
2. Read the form values using `FormData`.
3. Validate the values using `loginSchema` (Zod).
4. If validation fails, display the first validation error.
5. If validation succeeds, prepare the login payload.

### 4. Authenticate User

The form calls `login()` from `AuthProvider`.

The credentials are sent through the authentication API.

While the request is running:
- The loading state is enabled.
- Form fields are disabled.
- The submit button displays a loading indicator.

### 5. Handle Response

**On success:**
- Display a success message.
- Reset the form.
- Authentication state is updated by `AuthProvider`.
- The login page redirects the user to the appropriate dashboard.

**On failure:**

| HTTP Status | Displayed Message |
|---|---|
| 401 | Invalid email or password. |
| 403 | Your account is currently unavailable. |
| 422 | Please check your information. |
| 429 | Too many attempts. Please try again later. |
| Other | Something went wrong. Please try again. |
| Connection error | Unable to connect. Please try again. |

The loading state is reset after the request finishes.

### 6. Redirect Based on User Role

After successful authentication, `LoginPage` checks the user's role and redirects them:

| User Type | Destination |
|---|---|
| Housing Manager | `/housingmanager` |
| Housing Operator | `/housingoperator` |
| Housekeeper Supervisor | `/housekeepersupervisor` |
| Housekeeper Operator | `/housekeeper` |
| Student / Other | `/profile` |

Redirects use `router.replace()` to prevent returning to the login page through browser history.

## Related Components

- `AuthProvider` – Provides authentication state and login functionality.
- `loginSchema` – Validates login credentials.
- `FormField` – Reusable email input.
- `PasswordInput` – Reusable password input.
- `ApiError` – Handles API errors.

## Navigation

- New users can navigate to `/register` using the Create an account link.
- Authenticated users are redirected to their respective dashboards.