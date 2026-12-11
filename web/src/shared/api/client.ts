import createClient, { type Middleware } from "openapi-fetch";
import type { components, paths } from "./schema.gen";
import { ApiError, isApiError } from "./errors";

type ErrorEnvelope = components["schemas"]["Error"];

export { ApiError, isApiError };

/** The one place a 401 sends the user to sign-in, keeping the current page as `next`. */
export function redirectToSignIn() {
  const { pathname, search } = window.location;
  if (pathname === "/login") return;
  window.location.assign(`/login?next=${encodeURIComponent(pathname + search)}`);
}

export const errorMiddleware: Middleware = {
  async onResponse({ request, response }) {
    if (response.ok) return;
    const body = (await response.clone().json().catch(() => null)) as Partial<ErrorEnvelope> | null;
    // GET /me is the session probe (the _app guard redirects on its own) and /auth/* answers 401 for a
    // wrong password: neither may send the user away.
    const { pathname } = new URL(request.url);
    if (response.status === 401 && !(request.method === "GET" && pathname.endsWith("/me")) && !pathname.includes("/auth/")) redirectToSignIn();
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
