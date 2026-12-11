/**
 * Messages a UI component sends from its sandboxed iframe (backend/internal/node/domain/assistant/ui/base.html).
 * The iframe has an opaque origin, so the page checks `event.source` instead of the origin, and parses
 * every message: what comes out of a frame is untrusted input.
 */
export type FrameMessage =
  | { type: "saga:resize"; component: string; height: number }
  | { type: "saga:submit"; component: string; form: string; values: Record<string, string> };

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);

export function parseFrameMessage(data: unknown): FrameMessage | null {
  if (!isRecord(data) || typeof data.component !== "string") return null;
  if (data.type === "saga:resize" && typeof data.height === "number" && Number.isFinite(data.height)) {
    return { type: "saga:resize", component: data.component, height: data.height };
  }
  if (data.type === "saga:submit" && typeof data.form === "string" && isRecord(data.values)) {
    const values: Record<string, string> = {};
    for (const [k, v] of Object.entries(data.values).slice(0, 50)) if (typeof v === "string") values[k.slice(0, 64)] = v.slice(0, 2000);
    return { type: "saga:submit", component: data.component, form: data.form.slice(0, 64), values };
  }
  return null;
}

/** The component's document in the page's theme (tokens switch on the .dark class, as in the app). */
export function withTheme(html: string, dark: boolean) {
  return dark ? html.replace(/<html(\s|>)/i, '<html class="dark"$1') : html;
}

/** A form submission as the user message the assistant receives (mockup: nothing is saved). */
export function submissionText(title: string, values: Record<string, string>) {
  const lines = Object.entries(values).map(([k, v]) => `- ${k.replace(/_/g, " ")}: ${v}`);
  return [`${title}`, ...lines].join("\n");
}
