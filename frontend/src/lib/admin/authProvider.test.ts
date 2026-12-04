import { describe, it, expect, vi } from "vitest";
import { ApiError } from "@platform/api-client";
import type { UserMe } from "@platform/api-client";
import { createAuthProvider } from "./authProvider";

const admin: UserMe = {
  id: 1,
  email: "admin@test.com",
  firstName: "Admin",
  lastName: "One",
  affiliation: "um6p",
  role: "admin",
  status: "active",
  campus: "rabat",
  createdAt: "2026-01-01T00:00:00Z",
};

function fakeApi()
{
  return {
    login: vi.fn().mockResolvedValue({}),
    getMe: vi.fn().mockResolvedValue(admin),
    logout: vi.fn().mockResolvedValue(undefined),
  };
}

// ra-core always passes a query context; tests can pass an empty one.
const ctx = {} as any;

describe("createAuthProvider", () => {
  it("login calls the API and loads the user", async () => {
    const api = fakeApi();
    await createAuthProvider(api).login({ email: "a", password: "b" });
    expect(api.login).toHaveBeenCalledWith({ email: "a", password: "b" });
    expect(api.getMe).toHaveBeenCalled();
  });

  it("checkAuth loads the current user", async () => {
    const api = fakeApi();
    await expect(createAuthProvider(api).checkAuth(ctx)).resolves.toBeUndefined();
    expect(api.getMe).toHaveBeenCalled();
  });

  it("getPermissions returns the role", async () => {
    expect(await createAuthProvider(fakeApi()).getPermissions!(ctx)).toBe("admin");
  });

  it("getIdentity maps to id + fullName", async () => {
    expect(await createAuthProvider(fakeApi()).getIdentity!(ctx)).toEqual({
      id: 1,
      fullName: "Admin One",
    });
  });

  it("checkAuth rejects a suspended (403) user", async () => {
    const api = fakeApi();
    api.getMe.mockRejectedValue(new ApiError(403, { code: "account_suspended" }));
    await expect(createAuthProvider(api).checkAuth(ctx)).rejects.toBeInstanceOf(ApiError);
  });

  it("checkError rejects on 401, resolves on 403/409", async () => {
    const auth = createAuthProvider(fakeApi());
    await expect(auth.checkError(new ApiError(401, {}))).rejects.toBeInstanceOf(ApiError);
    await expect(auth.checkError(new ApiError(403, {}))).resolves.toBeUndefined();
    await expect(auth.checkError(new ApiError(409, {}))).resolves.toBeUndefined();
  });

  it("logout clears the cached user", async () => {
    const api = fakeApi();
    const auth = createAuthProvider(api);
    await auth.getPermissions!(ctx); // caches admin
    await auth.logout(ctx);
    expect(api.logout).toHaveBeenCalled();

    api.getMe.mockResolvedValue({ ...admin, role: "student" });
    expect(await auth.getPermissions!(ctx)).toBe("student"); // reloaded after clear
  });
});
