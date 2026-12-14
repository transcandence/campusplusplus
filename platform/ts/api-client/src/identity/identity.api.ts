import type { HttpClient } from "../client/types";

import type {
  LoginRequest,
  TokenResponse,
  UserMe,
  RegisterRequest,
  RegisterResponse,
  UpdateMeRequest,
  UserAdminView,
  UsersPage,
  AdminCreateUserRequest,
  AdminUpdateUserRequest,
  ListUsersParams,
  SessionSummary,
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

    async listSessions(): Promise<SessionSummary[]> {
      return http.request<SessionSummary[]>("/identity/sessions");
    },

    async revokeSession(sessionId: number): Promise<void> {
      return http.request<void>(
        `/identity/sessions/${sessionId}`,
        {
          method: "DELETE",
        },
      );
    },


    async listUsers(params: ListUsersParams = {}): Promise<UsersPage> {
      const query = new URLSearchParams();

      for (const [key, value] of Object.entries(params)) {
        if (value !== undefined) {
          query.set(key, String(value));
        }
      }

      const queryString = query.toString();
      const path = queryString
        ? `/identity/users?${queryString}`
        : "/identity/users";

      return http.request<UsersPage>(path);
    },

    getUserById(userId: number): Promise<UserAdminView> {
      return http.request<UserAdminView>(
        `/identity/users/${userId}`,
      );
    },

    createUser(data: AdminCreateUserRequest): Promise<UserAdminView> {
      return http.request<UserAdminView>(
        "/identity/users",
        {
          method: "POST",
          body: JSON.stringify(data),
        },
      );
    },

    updateUser(
      userId: number,
      data: AdminUpdateUserRequest,
      ): Promise<UserAdminView> {
        return http.request<UserAdminView>(
          `/identity/users/${userId}`,
          {
            method: "PATCH",
            body: JSON.stringify(data),
          },
        );
      },

    deleteUser(userId: number): Promise<void> {
      return http.request<void>(
        `/identity/users/${userId}`,
        {
          method: "DELETE",
        },
      );
    },
  };
}
