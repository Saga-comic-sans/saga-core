import type { Permission } from "../types";

export const MIN_PASSWORD = 12;

export const HOSPITAL_KINDS = ["chu", "eph", "ehs", "epsp", "clinic", "lab", "pharmacy"] as const;

export const ACTIONS: Permission["action"][] = ["create", "read", "verify", "release", "correct", "share"];
export const OBJECT_TYPES: Permission["objectType"][] = ["patient", "record", "lab_result", "prescription", "resource", "workflow"];
export const SCOPES: Permission["scope"][] = ["department", "hospital", "network"];

export interface DraftDepartment {
  key: string;
  name: string;
  head: string;
  beds: number;
  floor: string;
}

const DEFAULTS: [string, number][] = [
  ["Emergency", 40],
  ["Intensive care", 18],
  ["Cardiology", 64],
  ["Surgery", 44],
  ["Pediatrics", 36],
  ["Maternity", 32],
  ["Oncology", 30],
];

export const defaultDepartments = (): DraftDepartment[] =>
  DEFAULTS.map(([name, beds]) => ({ key: crypto.randomUUID(), name, head: "", beds, floor: "" }));

export function slugify(name: string) {
  const s = name
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 36)
    .replace(/-+$/, "");
  return s || "department";
}

/** Stable, unique slug ids for the drafts, in order: "icu", "icu-2", … */
export function withIds(drafts: DraftDepartment[]) {
  const seen = new Map<string, number>();
  return drafts.map((d) => {
    const base = slugify(d.name);
    const n = (seen.get(base) ?? 0) + 1;
    seen.set(base, n);
    return { ...d, id: n === 1 ? base : `${base}-${n}` };
  });
}

/** Rows of the permission matrix: one scope per object type, a set of actions. */
export type Matrix = Record<Permission["objectType"], { scope: Permission["scope"]; actions: Set<Permission["action"]> }>;

export function toMatrix(perms: Permission[]): Matrix {
  const m = Object.fromEntries(OBJECT_TYPES.map((o) => [o, { scope: "department" as Permission["scope"], actions: new Set<Permission["action"]>() }])) as Matrix;
  for (const p of perms) {
    m[p.objectType].scope = p.scope;
    m[p.objectType].actions.add(p.action);
  }
  return m;
}

export const fromMatrix = (m: Matrix): Permission[] =>
  OBJECT_TYPES.flatMap((objectType) => ACTIONS.filter((a) => m[objectType].actions.has(a)).map((action) => ({ action, objectType, scope: m[objectType].scope })));
