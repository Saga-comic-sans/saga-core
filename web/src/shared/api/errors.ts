/** Every non-2xx response, parsed from the shared error envelope (guides/contracts.md). */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    /** Field name to message; present on 422 validation errors. */
    readonly fields?: Record<string, string>,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export const isApiError = (e: unknown, status?: number): e is ApiError =>
  e instanceof ApiError && (status === undefined || e.status === status);

/** The node wants the second factor before it opens patient data (403 `second_factor_required`). */
export const isSecondFactorRequired = (e: unknown): e is ApiError => isApiError(e, 403) && e.code === "second_factor_required";
