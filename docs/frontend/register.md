# Register Page

## Purpose

The registration page allows new students to create a Campus++ account.

**Route:** `/register`

## Files

| File | Responsibility |
|---|---|
| `page.tsx` | Checks authentication and displays the registration page. |
| `register-form.tsx` | Contains the registration form and handles submission. |
| `register-form.module.css` | Styles the registration form. |
| `page.module.css` | Styles the page layout. |

## Registration Flow

### 1. Page initialization

When the visitor opens `/register`:

1. `RegisterPage` calls `useAuthRedirect()`.
2. The hook checks the current authentication state.
3. While authentication is loading, the page waits.
4. If the visitor is already authenticated, they are redirected to `/profile`.
5. Otherwise, the registration form is displayed.

See [Authentication Redirection](../../../docs/authentication/auth-redirection.md) for details about the shared hook.

### 2. Enter registration information

The visitor can provide:

- Full name (required).
- Email (required).
- Phone number (optional).
- Password (required).
- Confirm password (required).
- Affiliation (optional).
- Gender (optional).

The form uses reusable components:

- `FormField` for full name, email, and phone.
- `PasswordInput` for password fields.
- `Select` for affiliation and gender.

### 3. Form submission and validation

When the visitor clicks **Register**:

1. `handleSubmit()` prevents the browser's default form submission.
2. The form values are collected using `FormData`.
3. `Object.fromEntries()` converts the form entries into an object.
4. `registerSchema.safeParse()` validates the values.

The schema checks:

- Required fields and their length limits.
- Email format.
- Optional phone number.
- Password length (8–72 characters).
- Password confirmation.
- Valid gender and affiliation values.
- `userType` must be `"student"`.

If validation fails, the first validation error is displayed and the API request is not sent.

### 4. Prepare the registration payload

After successful validation, the form creates a `RegisterPayload` object.

It always includes:

- `fullName`
- `email`
- `password`
- `userType: "student"`

Optional fields are added only when they have values:

- `phone`
- `gender`
- `subtypeAttributes.affiliation`

The confirmation password is used for validation but is not sent to the API.

### 5. Send the registration request

The form calls:

```ts
await identityApi.register(payload);
```

While the request is running:

- `loading` becomes `true`.
- The fieldset is disabled.
- The button displays a loading indicator and "Creating account...".

### 6. Handle the response

**On success:**

- A success message is displayed.
- The form is reset.

**On failure:**

The form handles API errors according to their HTTP status:

| Status | Displayed message |
|---|---|
| `400` | Registration request could not be processed. |
| `409` | Email or phone already exists. |
| `422` | Invalid registration information or account type. |
| `429` | Too many attempts. |
| Other API errors | Something went wrong. |
| Connection errors | Unable to connect. |

The loading state is reset in the `finally` block, regardless of the result.

## Navigation

- **Already authenticated:** Redirected to `/profile`.
- **Already have an account?** The Log in link navigates to `/login`.

## Related Components and Services

| Component / Service | Responsibility |
|---|---|
| `useAuthRedirect` | Handles the authenticated visitor redirect. |
| `registerSchema` | Validates registration information. |
| `identityApi.register()` | Sends the registration request. |
| `ApiError` | Provides structured API error information. |
| `FormField` | Reusable text input component. |
| `PasswordInput` | Reusable password input component. |
| `Select` | Reusable select component. |

## Important Notes

- This page registers students only. The account type is fixed to `"student"`.
- Registration does not automatically log the visitor in in the shown implementation.
- The form does not navigate to another page after successful registration; it displays a success message and resets the fields.