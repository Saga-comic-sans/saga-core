/** Deterministic PRNG (mulberry32) so the demo data is identical on every machine. */
export function createRng(seed: number) {
  let a = seed >>> 0;
  const next = () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
  return {
    next,
    int: (min: number, max: number) => Math.floor(next() * (max - min + 1)) + min,
    pick: <T,>(arr: readonly T[]) => arr[Math.floor(next() * arr.length)],
    chance: (p: number) => next() < p,
    weighted: <T,>(items: readonly [T, number][]) => {
      const total = items.reduce((s, [, w]) => s + w, 0);
      let r = next() * total;
      for (const [v, w] of items) {
        if ((r -= w) <= 0) return v;
      }
      return items[items.length - 1][0];
    },
  };
}

export type Rng = ReturnType<typeof createRng>;

/** The demo's "now": seed timestamps are generated relative to the moment the data is created,
 *  and the store shifts them forward on reload so "2 min ago" stays "2 min ago". */
export const NOW = new Date();
export const minutesAgo = (m: number) => new Date(NOW.getTime() - m * 60_000).toISOString();
export const daysAgo = (d: number, hour = 9) => {
  const x = new Date(NOW);
  x.setDate(x.getDate() - d);
  x.setHours(hour, 0, 0, 0);
  return x.toISOString();
};
