# Housekeeper Supervisor Page

## Overview

The Housekeeper Supervisor page allows a housekeeper supervisor to manage cleaning shift assignments for housekeeper operators.

The supervisor can:

- Find a housekeeper operator using their email address.
- View the housekeeper's basic information.
- Select a residence.
- Select a date to retrieve its cleaning shifts.
- Assign the selected housekeeper to available shifts.
- Unassign the housekeeper from shifts already assigned to them.

## Route

`/housekeepersupervisor`

## Files

- `page.tsx` — Contains the page, access checks, housekeeper lookup, shift loading, assignment and unassignment logic.
- `page.module.css` — Defines the page layout, cards, inputs, buttons, messages, and responsive styling.

## Access Control

The page uses `useAuthRedirect` with these options:

- `requiredWorkerRole: "housekeeper_supervisor"` — Only users with this worker role can access the page.
- `whenUnauthenticated: "/login?returnTo=%2Fhousekeepersupervisor"` — Redirects unauthenticated users to login while preserving the intended destination.
- `whenUnauthorized: "/"` — Redirects users who do not have the required role.

While the access check is running, the page displays:

`Checking access permission...`

## Page Flow

### 1. Find a Housekeeper

The supervisor enters the housekeeper's email address and clicks **Find housekeeper**.

The page:

1. Clears previous housekeeper, residence, shift, and error state.
2. Checks that the email field is not empty.
3. Calls `housingApi.lookupHousingUser()` with the entered email.
4. Validates the returned user:
   - Their role must be `worker`.
   - Their worker role must be `housekeeper_operator`.
   - Their status must be `active`.
5. Stores the housekeeper's information.
6. Calls `housingApi.listResidences()` to retrieve available residences.

If no residences are returned, the page displays an error message.

The housekeeper's name, email, status, and campus ID are displayed after a successful lookup.

### 2. Select a Residence

The supervisor selects one of the residence buttons.

The selected residence is stored in `selectedResidence`.

Selecting a residence also calls `loadShifts()` using the selected residence ID and the currently selected date.

If no date has been selected, the function clears the shifts and does not make an API request.

### 3. Select a Shift Date

The date input becomes available after a residence has been selected.

When the supervisor chooses a date:

1. The date is stored in `selectedDate`.
2. `loadShifts()` is called with the selected residence ID and date.
3. The function calls `housingApi.listShifts()` to retrieve shifts for that residence and date.
4. The returned shifts are stored in `shifts`.

A loading message appears while the shifts are being retrieved. If the request fails, an error message is displayed.

### 4. Display Available Shifts

The page derives available shifts from the retrieved shifts.

A shift is considered available when:

- Its status is `planned`.
- Its `operatorId` is `null`.

Available shifts display:

- Shift ID.
- Start and end times.
- Shift status.
- A message indicating that no operator is assigned.
- An **Assign housekeeper** button.

If there are no available shifts and no shifts assigned to the selected housekeeper, the page displays a message indicating that no shifts were found for the selected residence and date.

### 5. Assign the Housekeeper to a Shift

When the supervisor clicks **Assign housekeeper**:

1. The page checks that a housekeeper, residence, and date are selected.
2. It stores the shift ID in `assigningShiftId` to track the assignment in progress.
3. It calls `housingApi.assignShiftOperator()` with:
   - The selected shift ID.
   - The housekeeper's ID as `operatorId`.
4. After a successful assignment, it calls `loadShifts()` again to refresh the shift list.
5. The shift should then appear in the assigned shifts section if the API returns it with the selected housekeeper's ID.

The button displays **Assigning...** while the operation is in progress.

If the request fails, the page displays an assignment error.

### 6. Display Assigned Shifts

The page derives assigned shifts from the retrieved shifts.

A shift is considered assigned to the selected housekeeper when:

- Its status is `planned`.
- Its `operatorId` matches the selected housekeeper's ID.

Each assigned shift displays:

- Shift ID.
- Start and end times.
- Shift status.
- Assigned operator ID.
- An **Unassign** button.

If there are no assigned shifts, the page displays a corresponding message.

### 7. Unassign the Housekeeper from a Shift

When the supervisor clicks **Unassign**:

1. The page checks that a residence and date are selected.
2. It stores the shift ID in `unassigningShiftId`.
3. It calls `housingApi.unassignShiftOperator()` with the selected shift ID.
4. After success, it calls `loadShifts()` again to refresh the shift list.
5. The shift should disappear from the selected housekeeper's assigned shifts if the API response reflects the unassignment.

The button displays **Unassigning...** while the operation is in progress.

If the request fails, the page displays an unassignment error.

## API Calls

The page uses `housingApi` from `@/lib/auth/api`.

| Method | Purpose |
|---|---|
| `lookupHousingUser({ email })` | Finds a user using their email address. |
| `listResidences()` | Retrieves available residences. |
| `listShifts({ residenceId, date })` | Retrieves cleaning shifts for a residence on a selected date. |
| `assignShiftOperator(shiftId, { operatorId })` | Assigns the selected housekeeper to a shift. |
| `unassignShiftOperator(shiftId)` | Removes the operator assignment from a shift. |

## State Management

The page uses React `useState` to manage:

- **Search:** `email`, `loading`, `error`.
- **Housekeeper:** `housekeeper`.
- **Residences:** `residences`, `selectedResidence`.
- **Shifts:** `shifts`, `selectedDate`, `shiftsLoading`, `shiftsError`.
- **Assignment:** `assigningShiftId`, `assignmentError`.
- **Unassignment:** `unassigningShiftId`, `unassignmentError`.

The available and assigned shift lists are derived from `shifts` using `filter()`. They are not stored as separate state variables.

## Error and Loading Handling

The page handles errors separately for different operations:

- Housekeeper lookup and residence loading use `error`.
- Shift retrieval uses `shiftsError`.
- Assignment uses `assignmentError`.
- Unassignment uses `unassignmentError`.

API errors are converted into readable messages using `getApiErrorMessage()`.

Loading states prevent conflicting operations and provide feedback:

- `loading` tracks housekeeper lookup.
- `shiftsLoading` tracks shift retrieval.
- `assigningShiftId` tracks the shift currently being assigned.
- `unassigningShiftId` tracks the shift currently being unassigned.

## Styling

The page uses CSS Modules through `page.module.css`.

The stylesheet provides:

- A centered page layout with a maximum width of 900px.
- Card-based sections for housekeeper lookup, residence selection, and shift management.
- Styled inputs and buttons.
- A visual state for the selected residence.
- Error message styling.
- Responsive layouts for tablet and mobile screen sizes.

Design values come from the project's CSS variables, including spacing, typography, colors, borders, and component dimensions.

## Important Notes

- The page only loads residences after a valid active housekeeper operator has been found.
- Selecting a residence or date triggers shift retrieval.
- Available shifts are limited to planned shifts without an assigned operator.
- Assigned shifts are limited to planned shifts assigned to the currently selected housekeeper.
- After assigning or unassigning a shift, the page reloads the shift list instead of manually modifying the local shift data.
- The page does not display shifts belonging to other operators as assigned shifts for the selected housekeeper.
- The navbar container currently exists in the JSX but has no content in the provided implementation.