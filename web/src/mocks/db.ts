import { currentUser, departments, hospitals, staff } from "./seed/network";
import { defaultColumns, seedPatients } from "./seed/patients";
import { seedResources } from "./seed/resources";
import { requests, workflows } from "./seed/workflows";
import { audit, notifications } from "./seed/insights";
import type { AssistantThread, AuditEntry, Column, CurrentUser, DepartmentId, Hospital, NetworkRequest, Notification, Patient, Resource, Staff, Workflow } from "./types";

/**
 * The in-memory node database. It plays the part of node-03's PostgreSQL:
 * seeded once, persisted to localStorage so edits survive reloads, and only
 * reached through src/api.
 */
export type { CurrentUser };

export interface Db {
  version: number;
  seededAt: number;
  user: CurrentUser;
  hospitals: Hospital[];
  staff: Staff[];
  patients: Patient[];
  columns: Record<DepartmentId, Column[]>;
  resources: Resource[];
  workflows: Workflow[];
  requests: NetworkRequest[];
  notifications: Notification[];
  audit: AuditEntry[];
  threads: AssistantThread[];
  settings: {
    hospitalName: string;
    node: string;
    syncIntervalSec: number;
    shareByDefault: boolean;
    offlineMode: boolean;
    notifyCritical: boolean;
    notifyRequests: boolean;
    notifyRecords: boolean;
    digest: "off" | "daily" | "weekly";
  };
}

const KEY = "saga.node-03.db";
const VERSION = 3;

function seed(): Db {
  const cols = Object.fromEntries(departments.map((d) => [d.id, structuredClone(defaultColumns)])) as Record<DepartmentId, Column[]>;
  return {
    version: VERSION,
    seededAt: Date.now(),
    user: structuredClone(currentUser),
    hospitals: structuredClone(hospitals),
    staff: structuredClone(staff),
    patients: seedPatients(),
    columns: cols,
    resources: seedResources(),
    workflows: structuredClone(workflows),
    requests: structuredClone(requests),
    notifications: structuredClone(notifications),
    audit: structuredClone(audit),
    threads: [],
    settings: {
      hospitalName: "CHU Alger",
      node: "node-03",
      syncIntervalSec: 5,
      shareByDefault: false,
      offlineMode: false,
      notifyCritical: true,
      notifyRequests: true,
      notifyRecords: true,
      digest: "daily",
    },
  };
}

const ISO = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/;

/** Shift every ISO timestamp forward by `ms` so relative times survive a reload. */
function shiftTimes<T>(value: T, ms: number): T {
  if (typeof value === "string") return (ISO.test(value) ? new Date(new Date(value).getTime() + ms).toISOString() : value) as T;
  if (Array.isArray(value)) return value.map((v) => shiftTimes(v, ms)) as T;
  if (value && typeof value === "object") {
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(value)) out[k] = shiftTimes(v, ms);
    return out as T;
  }
  return value;
}

function load(): Db {
  try {
    const raw = localStorage.getItem(KEY);
    if (raw) {
      const parsed = JSON.parse(raw) as Db;
      if (parsed.version === VERSION) {
        const shifted = shiftTimes(parsed, Date.now() - parsed.seededAt);
        shifted.seededAt = Date.now();
        shifted.threads ??= []; // saved before the assistant existed
        return shifted;
      }
    }
  } catch {
    // Storage blocked or corrupt: fall back to a fresh seed.
  }
  return seed();
}

export const db: Db = load();

let timer: ReturnType<typeof setTimeout> | undefined;
/** Persist after a mutation (debounced). */
export function commit() {
  clearTimeout(timer);
  timer = setTimeout(() => {
    try {
      localStorage.setItem(KEY, JSON.stringify({ ...db, seededAt: Date.now() }));
    } catch {
      // Quota or private mode: the session keeps working in memory.
    }
  }, 150);
}

/** Wipe local edits and reseed (Settings › Node › Reset demo data). */
export function resetDb() {
  try {
    localStorage.removeItem(KEY);
  } catch {
    /* ignore */
  }
  Object.assign(db, seed());
}

export function logAudit(action: string, target: string) {
  db.audit.unshift({ id: `a-${Date.now()}`, actor: db.user.name, action, target, at: new Date().toISOString(), node: db.settings.node });
}

export { departments };
