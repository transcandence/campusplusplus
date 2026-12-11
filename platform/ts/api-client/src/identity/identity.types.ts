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
