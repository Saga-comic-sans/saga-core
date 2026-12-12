import createClient, { type Middleware } from "openapi-fetch";
import type { components, paths } from "./schema.gen";
import { ApiError, isApiError } from "./errors";

type ErrorEnvelope = components["schemas"]["Error"];

export { ApiError, isApiError };

export function redirectToSignIn() {
  const { pathname, search } = window.location;
  if (pathname === "/login") return;
  window.location.assign(`/login?next=${encodeURIComponent(pathname + search)}`);
}

export const errorMiddleware: Middleware = {
  async onResponse({ request, response }) {
    if (response.ok) return;
    const body = (await response.clone().json().catch(() => null)) as Partial<ErrorEnvelope> | null;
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

// The host provisioner that starts new hospital nodes (demo only, backend/cmd/provisioner); not part of the node API.
const PROVISIONER = import.meta.env.VITE_PROVISIONER_URL ?? "http://localhost:7900";

export async function provisioner<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response;
  try {
    res = await fetch(PROVISIONER + path, { ...init, headers: { "Content-Type": "application/json" } });
  } catch {
    throw new ApiError(0, "unavailable", "The node provisioner is not running on this machine.");
  }
  const body = (await res.json().catch(() => ({}))) as Partial<ErrorEnvelope>;
  if (!res.ok) throw new ApiError(res.status, body.error ?? "unknown", body.message ?? res.statusText, body.fields);
  return body as T;
}
