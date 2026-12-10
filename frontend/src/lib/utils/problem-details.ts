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
        return "The requested student or resource could not be found.";

        case 409:
        return "This operation conflicts with the current housing information.";

        case 422:
        return "Some information is invalid. Please check your input.";

        case 503:
        return "The housing service is temporarily unavailable. Please try again later.";

        default:
        return fallback;
    }
    }
