import { ApiError } from "@platform/api-client";

 export function getApiErrorMessage(
    error: unknown,
    fallback: string,
    ): string
    {
    if (!(error instanceof ApiError)) {
        return fallback;
    }

    const problem = error.problem;

    if (error.validationErrors?.length) {
        const messages = error.validationErrors
        .map((item) => item.message)
        .filter((message): message is string =>
            typeof message === "string" && message.trim().length > 0
        );

        if (messages.length > 0) {
        return messages.join(" ");
        }
    }

    if (problem?.detail) {
        return problem.detail;
    }

    if (problem?.title) {
        return problem.title;
    }

    switch (error.status) {
      case 401:
        return "Your session has expired. Please log in again.";

      case 403:
        return "You don't have permission to perform this action.";

      case 404:
        return "The requested resource could not be found or is no longer available.";

      case 409:
        return "This operation conflicts with the current account state.";

      case 422:
        return "Some information is invalid. Please check your input.";

      case 429:
        return "Too many requests. Please wait before trying again.";

      case 503:
        return "The service is temporarily unavailable. Please try again later.";

      default:
        return fallback;
  }
}

export interface ProblemDetails {
  message: string;
  status: number | null;
  code: string | null;
  fields: Record<string, string>;
}

const FALLBACK_MESSAGE = "Something went wrong. Please try again.";

type RawProblem = {
  title?: unknown;
  detail?: unknown;
  status?: unknown;
  code?: unknown;
  errors?: unknown;
};

/**
 * Normalizes an error thrown by the API client into a user-facing message
 * plus the machine-readable status/code, and any field-level errors the
 * backend may include.
 */
export function toProblemDetails(error: unknown): ProblemDetails
{
  if (error instanceof ApiError)
  {
    const raw = error.data;

    // Some error bodies are a plain string rather than a Problem object.
    if (typeof raw === "string" && raw.trim() !== "")
    {
      return { message: raw, status: error.status, code: null, fields: {} };
    }

    const body = (raw ?? {}) as RawProblem;

    const message =
      typeof body.detail === "string" && body.detail.trim() !== ""
        ? body.detail
        : typeof body.title === "string" && body.title.trim() !== ""
          ? body.title
          : FALLBACK_MESSAGE;

    const fields: Record<string, string> = {};

    if (Array.isArray(body.errors))
    {
      for (const item of body.errors)
      {
        if (!item || typeof item !== "object") continue;

        const entry = item as { field?: unknown; code?: unknown; message?: unknown };
        if (typeof entry.field !== "string") continue;

        fields[entry.field] =
          typeof entry.message === "string"
            ? entry.message
            : typeof entry.code === "string"
              ? entry.code
              : "Invalid value";
      }
    }

    return {
      message,
      status: typeof body.status === "number" ? body.status : error.status,
      code: typeof body.code === "string" ? body.code : null,
      fields,
    };
  }

  if (error instanceof Error && error.message)
  {
    return { message: error.message, status: null, code: null, fields: {} };
  }

  return { message: FALLBACK_MESSAGE, status: null, code: null, fields: {} };
}
