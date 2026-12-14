import { describe, it, expect, vi } from "vitest";
import { createIdentityApi, type HttpClient } from "@platform/api-client";
import { createAdminDataProvider } from "./dataProvider";

function fakeHttp()
{
  const request = vi.fn();
  return { request, setTokens: vi.fn(), clearTokens: vi.fn() } as unknown as HttpClient & {
    request: ReturnType<typeof vi.fn>;
  };
}

describe("createAdminDataProvider", () => {
  it("getList maps params and returns total", async () => {
    const http = fakeHttp();
    http.request.mockResolvedValue({ data: [{ id: 1 }], meta: { total: 7 } });
    const dp = createAdminDataProvider(createIdentityApi(http));

    const result = await dp.getList("users", {
      pagination: { page: 2, perPage: 20 },
      sort: { field: "createdAt", order: "DESC" },
      filter: { q: "dent" },
    });

    expect(http.request).toHaveBeenCalledWith(
      "/identity/users?page=2&pageSize=20&sort=created_at&order=desc&q=dent",
    );
    expect(result).toEqual({ data: [{ id: 1 }], total: 7 });
  });

  it("getOne fetches by id", async () => {
    const http = fakeHttp();
    http.request.mockResolvedValue({ id: 3 });
    expect(await createAdminDataProvider(createIdentityApi(http)).getOne("users", { id: 3 })).toEqual({ data: { id: 3 } });
    expect(http.request).toHaveBeenCalledWith("/identity/users/3");
  });

  it("getMany fans out", async () => {
    const http = fakeHttp();
    http.request.mockImplementation((path: string) => Promise.resolve({ id: path }));
    const result = await createAdminDataProvider(createIdentityApi(http)).getMany("users", { ids: [1, 2] });
    expect(http.request).toHaveBeenCalledTimes(2);
    expect(result.data).toHaveLength(2);
  });

  it("create posts to the collection", async () => {
    const http = fakeHttp();
    http.request.mockResolvedValue({ id: 9 });
    const result = await createAdminDataProvider(createIdentityApi(http)).create("users", { data: { fullName: "A B" } });
    expect(http.request).toHaveBeenCalledWith("/identity/users", {
      method: "POST",
      body: JSON.stringify({ fullName: "A B" }),
    });
    expect(result).toEqual({ data: { id: 9 } });
  });

  it("update patches only changed fields", async () => {
    const http = fakeHttp();
    http.request.mockResolvedValue({ id: 3 });
    await createAdminDataProvider(createIdentityApi(http)).update("users", {
      id: 3,
      data: { firstName: "New", phone: "" },
      previousData: { firstName: "Old", phone: "123" },
    });
    expect(http.request).toHaveBeenCalledWith("/identity/users/3", {
      method: "PATCH",
      body: JSON.stringify({ firstName: "New", phone: null }),
    });
  });

  it("update skips the request when nothing changed", async () => {
    const http = fakeHttp();
    const result = await createAdminDataProvider(createIdentityApi(http)).update("users", {
      id: 3,
      data: { firstName: "Same" },
      previousData: { firstName: "Same" },
    });
    expect(http.request).not.toHaveBeenCalled();
    expect(result).toEqual({ data: { firstName: "Same" } });
  });

  it("delete calls DELETE and returns previousData", async () => {
    const http = fakeHttp();
    http.request.mockResolvedValue(undefined);
    const result = await createAdminDataProvider(createIdentityApi(http)).delete("users", { id: 3, previousData: { id: 3 } });
    expect(http.request).toHaveBeenCalledWith("/identity/users/3", { method: "DELETE" });
    expect(result).toEqual({ data: { id: 3 } });
  });

  it("bulk methods are explicitly unsupported", async () => {
    const http = fakeHttp();
    const dp = createAdminDataProvider(createIdentityApi(http));
    await expect(dp.updateMany("users", { ids: [1], data: {} })).rejects.toThrow(/not supported/);
    await expect(dp.deleteMany("users", { ids: [1] })).rejects.toThrow(/not supported/);
  });
});
