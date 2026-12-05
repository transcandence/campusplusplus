import { describe, it, expect } from "vitest";
import { buildListQuery, toListResult } from "./query";

describe("buildListQuery", () => {
  it("maps pagination and camelCase sort to backend params", () => {
    const q = buildListQuery({
      pagination: { page: 2, perPage: 50 },
      sort: { field: "firstName", order: "ASC" },
    });
    expect(q.get("page")).toBe("2");
    expect(q.get("pageSize")).toBe("50");
    expect(q.get("sort")).toBe("first_name");
    expect(q.get("order")).toBe("asc");
  });

  it("clamps page and pageSize to the backend range", () => {
    const q = buildListQuery({ pagination: { page: 0, perPage: 1000 } });
    expect(q.get("page")).toBe("1");
    expect(q.get("pageSize")).toBe("100");
  });

  it("omits sort for unsortable fields but keeps order", () => {
    const q = buildListQuery({ sort: { field: "phone", order: "DESC" } });
    expect(q.get("sort")).toBeNull();
    expect(q.get("order")).toBe("desc");
  });

  it("passes through filters and ignores empty ones", () => {
    const q = buildListQuery({
      filter: { q: "dent", role: "admin", status: "active", campus: "rabat" },
    });
    expect(q.get("q")).toBe("dent");
    expect(q.get("role")).toBe("admin");
    expect(q.get("status")).toBe("active");
    expect(q.get("campus")).toBe("rabat");

    const empty = buildListQuery({ filter: { q: "" } });
    expect(empty.get("q")).toBeNull();
  });
});

describe("toListResult", () => {
  it("maps data and meta.total", () => {
    const page = { data: [{ id: 1 }], meta: { total: 42 } };
    expect(toListResult(page)).toEqual({ data: [{ id: 1 }], total: 42 });
  });
});
