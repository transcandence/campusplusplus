# Housing Manager Page

## Purpose

The Housing Manager page allows authorized housing managers to assign accommodation to students by creating and managing their planned stays.

**Route:** `/housingmanager`

## Files

| File | Responsibility |
|---|---|
| `page.tsx` | Handles access control, student lookup, residence selection, dorm filtering, and stay management. |
| `page.module.css` | Styles the dashboard and its sections. |

## Housing Management Flow

### 1. Page initialization and access control

When a visitor opens `/housingmanager`:

1. `useAuthRedirect()` checks the authentication state.
2. If the visitor is not authenticated, they are redirected to `/login?returnTo=%2Fhousingmanager`.
3. The visitor must have the `housing_manager` worker role.
4. If they do not have the required role, they are redirected to `/`.
5. While access is being checked, the page displays a loading message.

See [Authentication Redirection](../../../docs/authentication/auth-redirection.md) for details.

### 2. Load residences

After access is granted, the page calls:

```ts
await housingApi.listResidences();
```

The returned residences are stored in `allResidences`.

If the request fails, an error message is displayed using `getApiErrorMessage()`.

Before a student is selected, the page uses the complete residence list.

### 3. Find a student

The housing manager enters a student's email and clicks **Find student**.

The `findStudent()` function:

1. Clears previous errors and selections.
2. Checks that an email was entered.
3. Calls `housingApi.lookupHousingUser()` with the email.
4. Checks that the returned user:
   - Has the `student` role.
   - Has an `active` status.
   - Has a supported gender (`male` or `female`).
5. Fetches the student's existing stays using `housingApi.listStays()`.
6. Looks for an existing stay with `planned` status.
7. Stores the student and any planned stay.
8. Loads residences compatible with the student's gender.

If the student does not meet the requirements, an error message is displayed and the assignment process cannot continue.

### 4. Filter residences by gender

The `loadResidences()` function retrieves residences and filters them according to the student's gender:

| Student gender | Required residence policy |
|---|---|
| Male | `male_only` |
| Female | `female_only` |

Only matching residences are displayed after a student is found.

The manager can then select a residence.

### 5. Select a residence

When a residence is selected:

- It becomes the selected residence.
- Previous dorm unit selections are cleared.
- Previous floor and unit-type filters are reset.
- Stay dates are cleared.
- The page calls `loadDormUnits()` to retrieve the residence's dorm units.

Residence selection is disabled if the student already has a planned stay.

### 6. Filter dorm units

The manager can narrow down dorm units using two filters:

- **Unit type:** Room or Apartment.
- **Floor:** A specific floor or all floors.

The page calls:

```ts
await housingApi.listDormUnits({
  residenceId,
  ...filters,
});
```

The returned units are filtered according to the selected unit type. Without a specific unit-type filter, only `room` and `apart` units are displayed.

When the initial list is loaded, the page also extracts the available floor IDs and codes.

Changing a filter clears the previously selected dorm unit and loads the updated list.

### 7. Select a dorm unit

The available dorm units are displayed as selectable buttons.

Each button shows:

- Unit code.
- Unit type.

When the manager selects a unit, it is stored in `selectedDormUnit`.

If no units match the selected filters, the page displays a message indicating that no dorm units were found.

### 8. Choose stay dates

After selecting a dorm unit, the manager can enter:

- Start date.
- End date.

The end-date input uses the selected start date as its minimum date.

Both dates are required before a stay can be created.

The page also checks that the end date is later than the start date.

### 9. Create a stay

When the manager clicks **Create stay**, `createStay()` checks that:

- A student has been selected.
- A residence has been selected.
- A dorm unit has been selected.
- Both dates have been entered.
- The end date is later than the start date.
- The student does not already have a planned stay.

If all checks pass, the page calls:

```ts
await housingApi.createStay({
  studentId: student.id,
  dormUnitId: selectedDormUnit.id,
  startDate,
  endDate,
});
```

**On success:**

- A success message is displayed.
- The student email is cleared.
- Student, residence, and dorm selections are reset.
- Filters and dates are cleared.

**On failure:**

- An error message is displayed using `getApiErrorMessage()`.

### 10. Cancel an existing planned stay

If the student already has a planned stay, the page displays:

- Existing stay start date.
- Existing stay end date.
- An optional cancellation reason.
- A **Cancel planned stay** button.

When the manager clicks the button:

1. The cancellation reason is trimmed.
2. The page calls `housingApi.cancelStay()` with the existing stay ID.
3. The reason is included only if it is not empty.

```ts
await housingApi.cancelStay(
  existingStay.id,
  reason ? { reason } : undefined,
);
```

**On success:**

- The existing planned stay is cleared.
- The cancellation reason is reset.
- A success message is displayed.
- The manager can create a new stay for the student.

**On failure:**

- An error message is displayed.

## Loading and Error States

The page manages separate loading states for different operations:

| State | Purpose |
|---|---|
| `loading` | Student lookup. |
| `unitsLoading` | Loading dorm units. |
| `creating` | Creating a stay. |
| `cancelling` | Cancelling a planned stay. |

API errors are converted into readable messages using `getApiErrorMessage()`.

## Related Components and Services

| Component / Service | Responsibility |
|---|---|
| `useAuthRedirect` | Checks authentication and the required worker role. |
| `housingApi.listResidences()` | Retrieves residences. |
| `housingApi.lookupHousingUser()` | Finds a user using their email. |
| `housingApi.listStays()` | Retrieves stays for the selected student. |
| `housingApi.listDormUnits()` | Retrieves dorm units and applies filters. |
| `housingApi.createStay()` | Creates a student's stay. |
| `housingApi.cancelStay()` | Cancels an existing planned stay. |
| `getApiErrorMessage()` | Converts API errors into readable messages. |

## Important Notes

- Only authenticated users with the `housing_manager` worker role can access this page.
- Only active student accounts with supported genders can proceed with accommodation assignment.
- Residence selection depends on the student's gender.
- A student with an existing planned stay must have it cancelled before another stay can be created.
- The page manages one student assignment at a time.
- The page performs client-side validation, while the backend remains responsible for enforcing housing rules.