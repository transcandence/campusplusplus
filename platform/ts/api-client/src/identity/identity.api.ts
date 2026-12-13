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

    async verifyEmail(token: string, password: string): Promise<void> {
      return http.request<void>(
        "/identity/auth/verify-email",
        {
          method: "POST",
          body: JSON.stringify({ token, password }),
        },
        false,
      );
    },

    async resendVerification(email: string): Promise<void> {
    return http.request<void>(
      "/identity/auth/resend-verification",
      {
        method: "POST",
        body: JSON.stringify({ email }),
      },
      false,
    );
  },

    async login(credentials: LoginRequest,): Promise<void>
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
    },
    
    refresh(): Promise<TokenResponse> {
      return http.refresh();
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

    async logout(): Promise<void> {
      try {
        await http.request<void>(
          "/identity/auth/logout",
          {
            method: "POST",
            credentials: "include",
          },
          false,
        );
      } finally {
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
