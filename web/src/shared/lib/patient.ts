export const fullName = (p: { firstName: string; lastName: string }): string => `${p.firstName} ${p.lastName}`;

export function ageOf(dob: string): number {
  const d = new Date(dob);
  const now = new Date();
  let a = now.getFullYear() - d.getFullYear();
  if (now < new Date(now.getFullYear(), d.getMonth(), d.getDate())) a--;
  return a;
}
