export const SHARE_DEFAULT_DAYS = 7;
export const SHARE_MAX_DAYS = 30;

export function dateInDays(n: number, from = new Date()): string {
  const d = new Date(from.getFullYear(), from.getMonth(), from.getDate() + n);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

export function expiryOf(date: string, now = Date.now()): string {
  const end = new Date(`${date}T23:59:59`).getTime();
  return new Date(Math.min(end, now + SHARE_MAX_DAYS * 86_400_000 - 60_000)).toISOString();
}
