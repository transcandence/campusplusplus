import { describe, it, expect } from "vitest";
import { ApiError } from "@platform/api-client";
import { toProblemDetails } from "./problem-details";

describe("toProblemDetails", () => {
  it("uses detail as the message", () => {
    const err = new ApiError(409, {
      status: 409,
      code: "user_already_exists",
      detail: "An account with this email or phone already exists",
    });
    const d = toProblemDetails(err);
    expect(d.message).toBe("An account with this email or phone already exists");
    expect(d.status).toBe(409);
    expect(d.code).toBe("user_already_exists");
    expect(d.fields).toEqual({});
  });

  it("falls back to title when detail is missing", () => {
    const err = new ApiError(403, { status: 403, title: "Forbidden" });
    expect(toProblemDetails(err).message).toBe("Forbidden");
  });

  it("handles a plain string body", () => {
    const err = new ApiError(500, "boom");
    expect(toProblemDetails(err).message).toBe("boom");
  });

  it("maps optional errors[] to fields", () => {
    const err = new ApiError(422, {
      status: 422,
      code: "validation_failed",
      errors: [{ field: "email", message: "Must be a valid email" }],
    });
    expect(toProblemDetails(err).fields).toEqual({ email: "Must be a valid email" });
  });

  it("falls back for non-ApiError values", () => {
    expect(toProblemDetails(new Error("network down")).message).toBe("network down");
    expect(toProblemDetails(null).message).toMatch(/Something went wrong/);
  });
});
