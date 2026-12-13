import { describe, it, expect } from "vitest";
import { diffUpdate } from "./diff";

describe("diffUpdate", () => {
  it("returns only changed fields", () => {
    const previous = { firstName: "Stu", email: "a@test.com", role: "student" };
    const next = { firstName: "Student", email: "a@test.com", role: "student" };
    expect(diffUpdate(previous, next)).toEqual({ firstName: "Student" });
  });

  it("turns a cleared nullable field into null", () => {
    const previous = { phone: "+212600000001", gender: "male" };
    const next = { phone: "", gender: "male" };
    expect(diffUpdate(previous, next)).toEqual({ phone: null });
  });

  it("returns an empty object when nothing changed", () => {
    const previous = { firstName: "Stu" };
    const next = { firstName: "Stu" };
    expect(diffUpdate(previous, next)).toEqual({});
  });

  it("returns the whole object for a new record", () => {
    expect(diffUpdate(undefined, { firstName: "New" })).toEqual({ firstName: "New" });
  });
});
