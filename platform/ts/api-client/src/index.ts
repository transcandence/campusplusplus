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
  // admin user management
  UserAdminView,
  UsersPage,
  AdminCreateUserRequest,
  AdminUpdateUserRequest,
  UserRole,
  UserStatus,
  WorkerRole,
} from "./identity/identity.types";