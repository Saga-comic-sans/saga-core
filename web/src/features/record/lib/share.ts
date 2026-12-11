// D-24: a share has a purpose and an expiry, 7 days by default and at most 30.
export const SHARE_DEFAULT_DAYS = 7;
export const SHARE_MAX_DAYS = 30;

/** yyyy-mm-dd of today + n days, in local time (the value of a date input). */
export function dateInDays(n: number, from = new Date()): string {
  const d = new Date(from.getFullYear(), from.getMonth(), from.getDate() + n);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

/** The share runs through the end of the chosen day (local time), never past the 30-day limit. */
export function expiryOf(date: string, now = Date.now()): string {
  const end = new Date(`${date}T23:59:59`).getTime();
  return new Date(Math.min(end, now + SHARE_MAX_DAYS * 86_400_000 - 60_000)).toISOString();
}
