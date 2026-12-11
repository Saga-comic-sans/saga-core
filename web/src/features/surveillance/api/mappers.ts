import type { components } from "@/shared/api/schema.gen";
import type { OutbreakAlert, ScanResult, Signal } from "../types";

type Schemas = components["schemas"];

// Schema type -> UI type.
export const toAlert = (w: Schemas["SurveillanceAlert"]): OutbreakAlert => ({
  id: w.id,
  hospitalNode: w.hospital.node,
  hospitalName: w.hospital.name,
  isLocal: w.isLocal,
  isLive: w.status === "open" || w.status === "acknowledged",
  isShared: w.sharedAt !== undefined,
  syndrome: w.syndrome,
  status: w.status,
  severity: w.severity,
  observed: w.observed,
  expected: w.expected,
  score: w.score,
  peakObserved: w.peakObserved,
  detectedAt: w.detectedAt,
  acknowledgedAt: w.acknowledgedAt,
  closedAt: w.closedAt,
  version: w.version,
});

export const toSignal = (w: Schemas["SurveillanceSignal"]): Signal => ({
  syndrome: w.syndrome,
  level: w.level,
  observed: w.observed,
  expected: w.expected,
  points: w.points,
  hasBaseline: w.points.some((p) => p.threshold !== undefined),
});

export const toScanResult = (w: Schemas["SurveillanceScan"]): ScanResult => ({ opened: w.opened, updated: w.updated, resolved: w.resolved });
