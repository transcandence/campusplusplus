import { describe, it, expect } from "vitest";
import { safeNextPath } from "./next-path";

describe("safeNextPath", () => {
  it("defaults to / when next is missing", () => {
    expect(safeNextPath("")).toBe("/");
    expect(safeNextPath("?foo=bar")).toBe("/");
  });

  it("accepts a same-origin absolute path", () => {
    expect(safeNextPath("?next=/admin")).toBe("/admin");
    expect(safeNextPath("?next=/admin/users/3")).toBe("/admin/users/3");
    expect(safeNextPath("?next=/admin%3Fx%3D1")).toBe("/admin?x=1");
  });

  it("rejects protocol-relative, absolute URLs and backslash tricks", () => {
    expect(safeNextPath("?next=//evil.com")).toBe("/");
    expect(safeNextPath("?next=/%5Cevil.com")).toBe("/");
    expect(safeNextPath("?next=https://evil.com")).toBe("/");
    expect(safeNextPath("?next=javascript:alert(1)")).toBe("/");
  });

  it("never returns to the login page", () => {
    expect(safeNextPath("?next=/login")).toBe("/");
    expect(safeNextPath("?next=/login?next=/admin")).toBe("/");
  });
});
