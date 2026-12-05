import { describe, it, expect } from "vitest";
import { createUserSchema, updateUserSchema, zodValidate } from "./users";

describe("createUserSchema", () => {
  const base = {
    fullName: "A B",
    email: "a@test.com",
    password: "password123",
    role: "student",
  };

  it("accepts a valid student", () => {
    expect(createUserSchema.safeParse(base).success).toBe(true);
  });

  it("requires workerRole for workers", () => {
    expect(createUserSchema.safeParse({ ...base, role: "worker" }).success).toBe(false);
  });

  it("rejects workerRole for non-workers", () => {
    expect(
      createUserSchema.safeParse({
        ...base,
        role: "student",
        workerRole: "housing_manager",
      }).success,
    ).toBe(false);
  });

  it("rejects short passwords and bad emails", () => {
    expect(createUserSchema.safeParse({ ...base, password: "short" }).success).toBe(false);
    expect(createUserSchema.safeParse({ ...base, email: "nope" }).success).toBe(false);
  });
});

describe("zodValidate", () => {
  it("returns field errors keyed by field", () => {
    const errors = zodValidate(createUserSchema)({
      fullName: "",
      email: "nope",
      password: "x",
      role: "student",
    });
    expect(errors.fullName).toBeTruthy();
    expect(errors.email).toBeTruthy();
    expect(errors.password).toBeTruthy();
  });

  it("returns {} when valid", () => {
    expect(
      zodValidate(createUserSchema)({
        fullName: "A B",
        email: "a@test.com",
        password: "password123",
        role: "student",
      }),
    ).toEqual({});
  });
});

describe("updateUserSchema", () => {
  const base = {
    firstName: "A",
    lastName: "B",
    email: "a@test.com",
    role: "student",
    status: "active",
  };

  it("accepts a valid update", () => {
    expect(updateUserSchema.safeParse(base).success).toBe(true);
  });

  it("requires workerRole when role is worker", () => {
    expect(updateUserSchema.safeParse({ ...base, role: "worker" }).success).toBe(false);
  });
});
