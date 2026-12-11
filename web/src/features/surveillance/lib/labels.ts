import type { MessageKey } from "@/i18n";
import type { AlertSeverity, AlertStatus, SignalLevel, Syndrome, SurveillanceSearch } from "../types";

export const SYNDROME_LABEL: Record<Syndrome, MessageKey> = {
  respiratory: "surveillance.syndrome.respiratory",
  gastrointestinal: "surveillance.syndrome.gastrointestinal",
  fever_sepsis: "surveillance.syndrome.fever_sepsis",
  rash: "surveillance.syndrome.rash",
  neurological: "surveillance.syndrome.neurological",
};

export const STATUS_LABEL: Record<AlertStatus, MessageKey> = {
  open: "surveillance.status.open",
  acknowledged: "surveillance.status.acknowledged",
  resolved: "surveillance.status.resolved",
  dismissed: "surveillance.status.dismissed",
};

export const SEVERITY_LABEL: Record<AlertSeverity, MessageKey> = {
  moderate: "surveillance.severity.moderate",
  high: "surveillance.severity.high",
};

export const LEVEL_LABEL: Record<SignalLevel, MessageKey> = {
  normal: "surveillance.level.normal",
  watch: "surveillance.level.watch",
  alert: "surveillance.level.alert",
};

/** Parses the page's search params; anything unknown falls back to the live list. */
export function parseSurveillanceSearch(s: Record<string, unknown>): SurveillanceSearch {
  return s.state === "all" ? { state: "all" } : {};
}

/** One decimal, the way expected counts are shown. */
export const oneDecimal = (n: number): string => (Math.round(n * 10) / 10).toString();
