import { describe, it, expect, vi, afterEach } from "vitest";
import { createHttpClient } from "./http-client";
import { ApiError } from "./errors";
import type { TokenResponse } from "../identity/identity.types";

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function makeStore(initial: string | null) {
  let accessToken: string | null = initial;
  let refreshToken: string | null = "refresh-1";
  const saved: TokenResponse[] = [];
  let cleared = 0;
  let authFailures = 0;

  return {
    get accessToken() {
      return accessToken;
    },
    get refreshToken() {
      return refreshToken;
    },
    saved,
    get cleared() {
      return cleared;
    },
    get authFailures() {
      return authFailures;
    },
    config: {
      getAccessToken: () => accessToken,
      getRefreshToken: () => refreshToken,
      setTokens: (tokens: TokenResponse) => {
        accessToken = tokens.accessToken;
        refreshToken = tokens.refreshToken;
        saved.push(tokens);
      },
      clearTokens: () => {
        accessToken = null;
        refreshToken = null;
        cleared += 1;
      },
      onAuthFailure: () => {
        authFailures += 1;
      },
    },
  };
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("HttpClient refresh", () => {
  it("sends the refresh token in the body and saves the rotated pair", async () => {
    const store = makeStore("old-access");
    const calls: Array<{ url: string; init?: RequestInit }> = [];

    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        calls.push({ url, init });

        if (url.endsWith("/identity/auth/refresh")) {
          return jsonResponse(200, {
            accessToken: "new-access",
            refreshToken: "refresh-2",
            expiresIn: 600,
            tokenType: "Bearer",
          });
        }

        // First /me call: expired access token. Retry: success.
        if (calls.filter((c) => c.url.endsWith("/identity/me")).length === 1) {
          return jsonResponse(401, { code: "invalid_token" });
        }
        return jsonResponse(200, { id: 1 });
      }),
    );

    const http = createHttpClient({ baseUrl: "http://api", ...store.config });
    const result = await http.request<{ id: number }>("/identity/me");

    expect(result).toEqual({ id: 1 });

    const refreshCall = calls.find((c) =>
      c.url.endsWith("/identity/auth/refresh"),
    );
    expect(refreshCall).toBeDefined();
    expect(refreshCall?.init?.method).toBe("POST");
    expect(refreshCall?.init?.body).toBe(
      JSON.stringify({ refreshToken: "refresh-1" }),
    );

    expect(store.saved).toHaveLength(1);
    expect(store.accessToken).toBe("new-access");
    expect(store.refreshToken).toBe("refresh-2");
  });

  it("refreshes only once when many requests fail with 401 at the same time", async () => {
    const store = makeStore("expired-access");
    let refreshCalls = 0;
    let meCalls = 0;

    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url.endsWith("/identity/auth/refresh")) {
          refreshCalls += 1;
          // Yield so the other requests can pile up on the same promise.
          await new Promise((resolve) => setTimeout(resolve, 5));
          return jsonResponse(200, {
            accessToken: "new-access",
            refreshToken: "refresh-2",
            expiresIn: 600,
            tokenType: "Bearer",
          });
        }

        meCalls += 1;
        // Each request's first attempt (old token) is 401; retries succeed.
        // The client sends the new token on retry, so distinguish by the
        // number of calls rather than by token value.
        if (meCalls <= 2) {
          return jsonResponse(401, { code: "invalid_token" });
        }
        return jsonResponse(200, { id: 1 });
      }),
    );

    const http = createHttpClient({ baseUrl: "http://api", ...store.config });

    const [a, b] = await Promise.all([
      http.request<{ id: number }>("/identity/me"),
      http.request<{ id: number }>("/identity/me"),
    ]);

    expect(a).toEqual({ id: 1 });
    expect(b).toEqual({ id: 1 });
    expect(refreshCalls).toBe(1);
  });

  it("clears tokens and calls onAuthFailure when refresh fails", async () => {
    const store = makeStore("expired-access");

    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url.endsWith("/identity/auth/refresh")) {
          return jsonResponse(401, { code: "invalid_refresh" });
        }
        return jsonResponse(401, { code: "invalid_token" });
      }),
    );

    const http = createHttpClient({ baseUrl: "http://api", ...store.config });

    await expect(http.request("/identity/me")).rejects.toBeInstanceOf(ApiError);

    expect(store.cleared).toBeGreaterThanOrEqual(1);
    expect(store.authFailures).toBe(1);
    expect(store.accessToken).toBeNull();
    expect(store.refreshToken).toBeNull();
  });

  it("does not call the refresh endpoint when no refresh token is stored", async () => {
    const store = makeStore("expired-access");
    store.config.getRefreshToken = () => null;

    const urls: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        urls.push(url);
        return jsonResponse(401, { code: "invalid_token" });
      }),
    );

    const http = createHttpClient({ baseUrl: "http://api", ...store.config });

    await expect(http.request("/identity/me")).rejects.toBeInstanceOf(ApiError);

    expect(urls.some((u) => u.endsWith("/identity/auth/refresh"))).toBe(false);
    expect(store.authFailures).toBe(1);
  });
});
