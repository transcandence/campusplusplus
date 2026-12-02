import type { HttpClient } from "../client/types";

import type {
  LoginRequest,
  TokenResponse,
  UserMe,
  RegisterRequest,
  RegisterResponse,
  UpdateMeRequest
} from "./identity.types";

export function createIdentityApi(http: HttpClient) {
  return {

    async register(data: RegisterRequest): Promise<RegisterResponse> {
      return http.request<RegisterResponse>(
        "/identity/auth/register",
        {
          method: "POST",
          body: JSON.stringify(data),
        },
        false,
      );
    },

    async login(credentials: LoginRequest,): Promise<TokenResponse>
    {
      const tokens = await http.request<TokenResponse>(
        "/identity/auth/login",
        {
          method: "POST",
          body: JSON.stringify(credentials),
          credentials: "include",
        },
        false,
      );

      http.setTokens(tokens);
      return tokens;
    },
    
    async refresh(): Promise<TokenResponse> {
    const tokens = await http.request<TokenResponse>(
    "/identity/auth/refresh",
    {
      method: "POST",
      credentials: "include",
    },
    false,
    );

    http.setTokens(tokens);
    return tokens;
    },

    getMe(): Promise<UserMe> 
    {
      return http.request<UserMe>("/identity/me");
    },

    updateMe(data: UpdateMeRequest): Promise<UserMe> {
        return http.request<UserMe>(
        "/identity/me",
        {
          method: "PUT",
          body: JSON.stringify(data),
        },
      );
    },

    async logout(): Promise<void> 
    {
      const refreshToken = http.getRefreshToken?.() ?? null;

      try 
      {
        // Logout requires the refresh token in the body so the server can
        // revoke the session; without one there is nothing to revoke.
        if (refreshToken)
        {
          await http.request<void>(
            "/identity/auth/logout",
            {
              method: "POST",
              body: JSON.stringify({ refreshToken }),
            },
            false,
          );
        }
      } 
      finally 
      {
        http.clearTokens();
      }
    },

    async logoutAll(): Promise<void> 
    {
      await http.request<void>("/identity/auth/logout-all", {
        method: "POST",
      });

      http.clearTokens();
    },
  };
}
