/** Formatting helpers in SAGA's voice: "2 min ago", "2 Dec 2026", 24 h times. */
const rtf = new Intl.RelativeTimeFormat("en", { numeric: "auto" });

export function ago(iso: string, now = Date.now()) {
  const s = Math.round((now - new Date(iso).getTime()) / 1000);
  if (s < 45 && s > -45) return s >= 0 ? "just now" : "in a moment";
  const m = Math.round(s / 60);
  if (Math.abs(m) < 60) return m > 0 ? `${m} min ago` : `in ${-m} min`;
  const h = Math.round(m / 60);
  if (Math.abs(h) < 24) return m > 0 ? `${h} h ago` : `in ${-h} h`;
  const d = Math.round(h / 24);
  if (d === 1) return "yesterday";
  return rtf.format(-d, "day");
}

export const day = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
export const dayShort = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short" });
export const time = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
export const num = (n: number) => n.toLocaleString("en-US");

/** Countdown "08:42" until an ISO time; negative means overdue. */
export function countdown(iso: string, now = Date.now()) {
  const s = Math.round((new Date(iso).getTime() - now) / 1000);
  const a = Math.abs(s);
  const mm = Math.floor(a / 60);
  const hh = Math.floor(mm / 60);
  const txt = hh > 0 ? `${hh} h ${String(mm % 60).padStart(2, "0")}` : `${String(mm).padStart(2, "0")}:${String(a % 60).padStart(2, "0")}`;
  return { overdue: s < 0, text: txt };
}
