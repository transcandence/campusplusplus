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

export function createAuthProvider(api: IdentityApiLike): AuthProvider
{
  let cachedUser: UserMe | null = null;

  async function loadMe(): Promise<UserMe>
  {
    const me = await api.getMe();
    cachedUser = me;
    return me;
  }

  return {
    async login(params: { email: string; password: string })
    {
      await api.login({ email: params.email, password: params.password });
      await loadMe();
    },

    async logout()
    {
      try
      {
        await api.logout();
      }
      finally
      {
        cachedUser = null;
      }
    },

    async checkAuth()
    {
      try
      {
        await loadMe();
      }
      catch (error)
      {
        // A suspended user gets 403 from /me (the http client only redirects
        // on 401/refresh failure), so send them to login ourselves.
        if (error instanceof ApiError && error.status === 403)
        {
          cachedUser = null;
          redirectToLogin();
        }
        throw error;
      }
    },

    async checkError(error: unknown)
    {
      const { status } = toProblemDetails(error);

      // Dead session → let react-admin log out / redirect.
      if (status === 401)
      {
        throw error;
      }

      // 403 (forbidden / self / last_admin) and 409/422 stay on the page so
      // the screen can show the message.
    },

    async getPermissions()
    {
      const me = cachedUser ?? (await loadMe());
      return me.role;
    },

    async getIdentity(): Promise<UserIdentity>
    {
      const me = cachedUser ?? (await loadMe());
      return {
        id: me.id,
        fullName: `${me.firstName} ${me.lastName}`.trim(),
      };
    },
  };
}
