import type { AuthProvider, UserIdentity } from "ra-core";
import type { LoginRequest, UserMe } from "@platform/api-client";
import { ApiError } from "@platform/api-client";

import { redirectToLogin } from "../auth/redirect";
import { toProblemDetails } from "../utils/problem-details";

type IdentityApiLike = {
  login(credentials: LoginRequest): Promise<unknown>;
  getMe(): Promise<UserMe>;
  logout(): Promise<void>;
};

export function createAuthProvider(api: IdentityApiLike): AuthProvider {
  let cachedUser: UserMe | null = null;

  async function loadMe(): Promise<UserMe> {
    const me = await api.getMe();
    cachedUser = me;
    return me;
  }

  // Send the browser to the real login page and never settle, so react-admin
  // renders nothing (and never shows its own /login route) while we leave.
  function leaveToLogin(): Promise<never> {
    cachedUser = null;
    redirectToLogin();
    return new Promise<never>(() => { });
  }

  return {
    async login(params: { email: string; password: string }) {
      await api.login({ email: params.email, password: params.password });
      await loadMe();
    },

    async logout() {
      try {
        await api.logout();
      }
      catch {
        // The session may already be dead; nothing to undo.
      }
      finally {
        cachedUser = null;
      }
      redirectToLogin();
      return false; // we redirect ourselves; skip react-admin's own redirect
    },

    async checkAuth() {
      try {
        await loadMe();
      }
      catch (error) {
        // 401 = dead session, 403 = suspended user.
        if (
          error instanceof ApiError &&
          (error.status === 401 || error.status === 403)
        ) {
          return leaveToLogin();
        }
        throw error;
      }
    },

    async checkError(error: unknown) {
      const { status } = toProblemDetails(error);

      // Dead session → leave to the real login page.
      if (status === 401) {
        return leaveToLogin();
      }

      // 403 (forbidden / self / last_admin) and 409/422 stay on the page so
      // the screen can show the message.
    },

    async getPermissions() {
      const me = cachedUser ?? (await loadMe());
      return me.role;
    },

    async getIdentity(): Promise<UserIdentity> {
      const me = cachedUser ?? (await loadMe());
      return {
        id: me.id,
        fullName: `${me.firstName} ${me.lastName}`.trim(),
      };
    },
  };
}
