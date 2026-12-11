import type { PatientStatus } from "@/mocks/types";
import type { StatusTone } from "@/components/ui/badges";

export const STATUS: Record<PatientStatus, { label: string; tone: StatusTone }> = {
  admitted: { label: "Admitted", tone: "good" },
  critical: { label: "Critical", tone: "critical" },
  observation: { label: "Observation", tone: "attention" },
  outpatient: { label: "Outpatient", tone: "neutral" },
  discharged: { label: "Discharged", tone: "neutral" },
  transfer: { label: "Transfer", tone: "attention" },
};

export const STATUS_ORDER: PatientStatus[] = ["admitted", "critical", "observation", "outpatient", "transfer", "discharged"];
export const BLOOD_TYPES = ["O−", "O+", "A−", "A+", "B−", "B+", "AB−", "AB+"];
