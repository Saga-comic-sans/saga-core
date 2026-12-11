export const SYNDROMES = ["respiratory", "gastrointestinal", "fever_sepsis", "rash", "neurological"] as const;
export type Syndrome = (typeof SYNDROMES)[number];

export type AlertStatus = "open" | "acknowledged" | "resolved" | "dismissed";
export type AlertSeverity = "moderate" | "high";
export type SignalLevel = "normal" | "watch" | "alert";
/** Which alerts a list shows: live (open or acknowledged) or all. */
export type AlertState = "live" | "all";
/** What a member can do with a live alert of this hospital. */
export type AlertAction = "acknowledged" | "dismissed";

/** A rise of one syndrome at one hospital. Counts only, never patient rows. */
export interface OutbreakAlert {
  id: string;
  hospitalNode: string;
  hospitalName: string;
  /** Raised by this hospital's detector; other hospitals' alerts are read-only here. */
  isLocal: boolean;
  isLive: boolean;
  /** Sent to the other hospitals. Always false until messaging between hospitals exists. */
  isShared: boolean;
  syndrome: Syndrome;
  status: AlertStatus;
  severity: AlertSeverity;
  observed: number;
  expected: number;
  score: number;
  peakObserved: number;
  detectedAt: string;
  acknowledgedAt?: string;
  closedAt?: string;
  version: number;
}

/** One 24 h window of a signal; expected and threshold are absent before a baseline exists. */
export interface SignalPoint {
  end: string;
  admissions: number;
  expected?: number;
  threshold?: number;
}

/** The trend of one syndrome at this hospital. */
export interface Signal {
  syndrome: Syndrome;
  level: SignalLevel;
  observed: number;
  expected: number;
  points: SignalPoint[];
  hasBaseline: boolean;
}

export interface ScanResult {
  opened: number;
  updated: number;
  resolved: number;
}

/** URL state of the surveillance page. */
export interface SurveillanceSearch {
  state?: "all";
}
