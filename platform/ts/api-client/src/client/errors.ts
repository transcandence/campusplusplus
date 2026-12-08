export interface ApiProblem {
  type?: string;
  title?: string;
  status?: number;
  detail?: string;
  code?: string;
  requestId?: string;
}

export interface ApiValidationProblem extends ApiProblem {
  errors?: {
    field: string;
    code: string;
    message?: string;
  }[];
}

export class ApiError extends Error {
  constructor(
    public status: number,
    public data: unknown,
  ) {
    const problem = data as ApiProblem | null;

    super(
      problem?.detail ||
      problem?.title ||
      `API request failed with status ${status}`,
    );

    this.name = "ApiError";
  }

  get problem(): ApiProblem | null {
    if (!this.data || typeof this.data !== "object") {
      return null;
    }

    return this.data as ApiProblem;
  }

  get code(): string | undefined {
    return this.problem?.code;
  }

  get requestId(): string | undefined {
    return this.problem?.requestId;
  }

  get validationErrors() {
    return (this.problem as ApiValidationProblem | null)?.errors;
  }
}
