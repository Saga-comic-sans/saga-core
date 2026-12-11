import { db } from "@/mocks/db";
import type { CurrentUser } from "@/mocks/types";
import { delay } from "@/mocks/latency";

const SESSION = "saga.session";

export function isSignedIn() {
  try {
    return localStorage.getItem(SESSION) === "1";
  } catch {
    return true;
  }
}

/** Mock sign-in: any staff e-mail of this node with a password of 8+ characters. */
export async function signIn(email: string, password: string): Promise<CurrentUser> {
  await delay(700, 1100);
  if (password.length < 8) throw new Error("Wrong e-mail or password.");
  const known = db.staff.find((s) => s.email.toLowerCase() === email.toLowerCase().trim());
  if (!known && !email.includes("@")) throw new Error("Wrong e-mail or password.");
  try {
    localStorage.setItem(SESSION, "1");
  } catch {
    /* ignore */
  }
  return structuredClone(db.user);
}

export async function signOut() {
  await delay(200, 400);
  try {
    localStorage.removeItem(SESSION);
  } catch {
    /* ignore */
  }
}

export async function joinNode(_: { hospital: string; node: string; code: string }) {
  await delay(900, 1400);
  try {
    localStorage.setItem(SESSION, "1");
  } catch {
    /* ignore */
  }
}
