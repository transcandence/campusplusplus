import type { components, operations } from "../generated/housing";


export type StayStatus = components["schemas"]["StayStatus"];
export type CleaningRequestStatus = components["schemas"]["CleaningRequestStatus"];
export type CleaningSlot = components["schemas"]["CleaningSlot"];
export type CleaningShiftStatus = components["schemas"]["CleaningShiftStatus"];
export type CleaningTaskStatus = components["schemas"]["CleaningTaskStatus"];
export type DormUnitType = components["schemas"]["DormUnitType"];
export type ResidenceGenderPolicy = components["schemas"]["ResidenceGenderPolicy"];

export type Stay = components["schemas"]["Stay"];
export type Residence = components["schemas"]["Residence"];
export type DormUnit = components["schemas"]["DormUnit"];
export type CleaningRequest = components["schemas"]["CleaningRequest"];
export type CleaningShift = components["schemas"]["CleaningShift"];
export type CleaningTask = components["schemas"]["CleaningTask"];
export type HousekeeperAssignment = components["schemas"]["HousekeeperAssignment"];

export type CreateStayRequest = components["schemas"]["CreateStayRequest"];

export type CancelStayRequest = components["schemas"]["CancelStayRequest"];

export type CleaningRequestInput = components["schemas"]["CleaningRequestInput"];

export type CreateHousekeeperAssignmentRequest = components["schemas"]["CreateHousekeeperAssignmentRequest"];

export type ListStaysQuery = NonNullable<operations["listStays"]["parameters"]["query"]>;

export type ListMyShiftsQuery = NonNullable<operations["listMyShifts"]["parameters"]["query"]>;

export type ListCleaningTasksQuery = NonNullable<operations["listCleaningTasks"]["parameters"]["query"]>;

export type ListResidencesQuery = NonNullable<operations["listResidences"]["parameters"]["query"]>;

export type ListDormUnitsQuery = NonNullable<operations["listDormUnits"]["parameters"]["query"]>;

export type HousingUserLookup = components["schemas"]["HousingUserLookup"];

export type LookupHousingUserQuery = NonNullable<operations["lookupHousingUser"]["parameters"]["query"]>;

export type ListHousekeeperAssignmentsQuery = NonNullable<
    operations["listHousekeeperAssignments"]["parameters"]["query"]>;

export type ListShiftsQuery = NonNullable<operations["listShifts"]["parameters"]["query"]>;

export type AssignShiftOperatorRequest = components["schemas"]["AssignShiftOperatorRequest"];