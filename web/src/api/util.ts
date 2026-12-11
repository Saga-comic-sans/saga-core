import { delay } from "@/mocks/latency";

export async function respond<T>(fn: () => T, min?: number, max?: number): Promise<T> {
  await delay(min, max);
  return structuredClone(fn());
}

export class NotFoundError extends Error {
  constructor(what: string) {
    super(`${what} was not found on this node`);
    this.name = "NotFoundError";
  }
}
