import createClient, { type Middleware } from "openapi-fetch";
import type { components, paths } from "./schema.gen";

type ErrorEnvelope = components["schemas"]["Error"];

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

/** The one place a 401 sends the user to sign-in, keeping the current page as `next`. */
export function redirectToSignIn() {
  const { pathname, search } = window.location;
  if (pathname === "/login") return;
  window.location.assign(`/login?next=${encodeURIComponent(pathname + search)}`);
}

export const errorMiddleware: Middleware = {
  async onResponse({ response }) {
    if (response.ok) return;
    const body = (await response.clone().json().catch(() => null)) as Partial<ErrorEnvelope> | null;
    if (response.status === 401) redirectToSignIn();
    throw new ApiError(
      response.status,
      body?.error ?? "unknown",
      body?.message ?? response.statusText,
      body?.fields,
    );
  },
};

export const client = createClient<paths>({ baseUrl: "/api/v1", credentials: "include" });
client.use(errorMiddleware);
