export { createHttpClient } from "./client/http-client";
export { ApiError } from "./client/errors";

export { createIdentityApi } from "./identity/identity.api";

export type { HttpClient, HttpClientConfig } from "./client/types";

export type {
  LoginRequest,
  LogoutRequest,
  RefreshRequest,
  TokenResponse,
  UserMe,
  Problem,
} from "./identity/identity.types";


export { createHousingApi } from "./housing/housing.api";

export type {
  Stay,
  Residence,
  DormUnit,
  CleaningRequest,
  CleaningShift,
  CleaningTask,
  HousekeeperAssignment,
  CreateStayRequest,
  CancelStayRequest,
  CleaningRequestInput,
  CreateHousekeeperAssignmentRequest,
  ListStaysQuery,
  ListMyShiftsQuery,
  ListCleaningTasksQuery,
  ListResidencesQuery,
  ListDormUnitsQuery,
  HousingUserLookup,
} from "./housing/housing.types";