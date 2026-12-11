import type { SearchHit } from "../types";

const UUID_LEN = 36;

/** "Request access" hit of an offline node: its id is `<hospital uuid>-<patient uuid>` (backend search module). */
export interface RemoteRequest {
  hospitalId: string;
  hospitalName: string;
  patientRef: string;
}

/**
 * The access request a hit stands for, or null when the hit is something else.
 * The patient reference is the MRN of the first patient hit, the one the remote hits are about.
 */
export function toRemoteRequest(hit: SearchHit, all: SearchHit[]): RemoteRequest | null {
  if (hit.kind !== "remote" || !hit.detail.startsWith("Request access")) return null;
  const mrn = all.find((h) => h.kind === "patient")?.detail.match(/^MRN (\S+)/)?.[1];
  if (!mrn || hit.id.length <= UUID_LEN) return null;
  return { hospitalId: hit.id.slice(0, UUID_LEN), hospitalName: hit.title.split(" at ").slice(1).join(" at "), patientRef: mrn };
}
