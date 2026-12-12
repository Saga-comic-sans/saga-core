import { project } from "./geo";

// Static copy of the seeded demo network (src/mocks/seed/network.ts) for the public landing page:
// the landing renders before sign-in, so it cannot read the node API.
export type DemoStatus = "local" | "online" | "syncing" | "offline";

export interface DemoHospital {
  id: string;
  name: string;
  node: string;
  city: string;
  status: DemoStatus;
  /** Latency, sync progress or last-seen, as the dashboard prints it. */
  meta: string;
  ago: string;
  beds: number;
  oneg: number;
  vent: number;
  resources: number;
  workflows: number;
  x: number;
  y: number;
}

type Row = [id: string, name: string, node: string, city: string, status: DemoStatus, lng: number, lat: number, meta: string, ago: string, beds: number, oneg: number, vent: number, resources: number, workflows: number];

const rows: Row[] = [
  ["alger", "CHU Alger", "node-03", "Alger", "local", 3.06, 36.75, "", "", 12, 8, 3, 5, 7],
  ["oran", "CHU Oran", "node-07", "Oran", "online", -0.63, 35.7, "42 ms", "1 min", 18, 12, 4, 9, 3],
  ["tizi", "CHU Tizi Ouzou", "node-05", "Tizi Ouzou", "online", 4.05, 36.71, "28 ms", "1 min", 9, 5, 2, 4, 3],
  ["constantine", "CHU Constantine", "node-11", "Constantine", "online", 6.61, 36.37, "61 ms", "2 min", 21, 14, 6, 11, 4],
  ["tlemcen", "CHU Tlemcen", "node-09", "Tlemcen", "online", -1.32, 34.88, "57 ms", "3 min", 7, 6, 2, 3, 2],
  ["laghouat", "EPH Laghouat", "node-14", "Laghouat", "online", 2.87, 33.8, "88 ms", "4 min", 5, 3, 1, 2, 2],
  ["setif", "CHU Sétif", "node-12", "Sétif", "syncing", 5.41, 36.19, "64%", "6 min", 11, 9, 3, 6, 3],
  ["annaba", "CHU Annaba", "node-16", "Annaba", "offline", 7.77, 36.9, "3 h", "3 h", 0, 0, 0, 0, 2],
];

export const HOSPITALS: DemoHospital[] = rows.map(([id, name, node, city, status, lng, lat, meta, ago, beds, oneg, vent, resources, workflows]) => {
  const [x, y] = project(lng, lat);
  return { id, name, node, city, status, meta, ago, beds, oneg, vent, resources, workflows, x, y };
});

export const HOME = HOSPITALS[0];
export const PEERS = HOSPITALS.slice(1);
export const byId = (id: string): DemoHospital => HOSPITALS.find((h) => h.id === id) ?? HOME;

/** Curved link from the home node, bowing north like the dashboard's sync arcs. */
export function arc(to: DemoHospital, from: DemoHospital = HOME): string {
  const mx = (from.x + to.x) / 2;
  const my = (from.y + to.y) / 2 - Math.abs(from.x - to.x) * 0.18 - 20;
  return `M${from.x} ${from.y} Q${Math.round(mx)} ${Math.round(my)} ${to.x} ${to.y}`;
}

/** Point halfway along `arc` (quadratic Bézier at t = 0.5). */
export function arcMid(to: DemoHospital, from: DemoHospital = HOME): [number, number] {
  const cx = (from.x + to.x) / 2;
  const cy = (from.y + to.y) / 2 - Math.abs(from.x - to.x) * 0.18 - 20;
  return [Math.round((from.x + 2 * cx + to.x) / 4), Math.round((from.y + 2 * cy + to.y) / 4)];
}
