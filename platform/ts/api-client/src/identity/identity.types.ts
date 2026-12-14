import type { components, operations } from "../generated/identity";


export type RegisterRequest = components["schemas"]["RegisterRequest"];
export type LoginRequest = components["schemas"]["LoginRequest"];
export type RefreshRequest = components["schemas"]["RefreshRequest"];
export type LogoutRequest = components["schemas"]["LogoutRequest"];
export type UpdateMeRequest = components["schemas"]["UpdateMeRequest"];

export type TokenResponse = operations["login"]["responses"][200]["content"]["application/json"];

export type RegisterResponse = operations["register"]["responses"][201]["content"]["application/json"];

export type UserMe = operations["getMe"]["responses"][200]["content"]["application/json"];

export type Problem = components["schemas"]["Problem"];

export type UserAdminView = components["schemas"]["UserAdminView"];
export type UsersPage = components["schemas"]["UsersPage"];
export type AdminCreateUserRequest = components["schemas"]["AdminCreateUserRequest"];
export type AdminUpdateUserRequest = components["schemas"]["AdminUpdateUserRequest"];
export type UserRole = components["schemas"]["UserRole"];
export type UserStatus = components["schemas"]["UserStatus"];
export type WorkerRole = components["schemas"]["WorkerRole"];
export type ListUsersParams = NonNullable<operations["listUsers"]["parameters"]["query"]>;

export type SessionSummary = components["schemas"]["SessionSummary"];
export type VerifyEmailRequest = components["schemas"]["VerifyEmailRequest"];
export type ResendVerificationRequest = components["schemas"]["ResendVerificationRequest"];
