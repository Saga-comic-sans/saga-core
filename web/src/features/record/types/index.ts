import type { components } from "@/shared/api/schema.gen";

type S = components["schemas"];
export type Patient = S["Patient"];
export type RecordEvent = S["RecordEvent"];
export type RecordComment = S["RecordComment"];
export type RecordVersion = S["RecordVersion"];
export type RecordShare = S["RecordShare"];
export type Vital = S["Vital"];
export type Medication = S["Medication"];
export type RecordPresence = S["RecordPresence"];
export type PatientFile = S["PatientFile"];
export type ShareRequest = S["ShareRequest"];
export type NewComment = S["NewComment"];
export type Staff = S["Staff"];
export type Hospital = S["Hospital"];

/** `?share=1` opens the share dialog (the patient list's row menu links here). */
export interface RecordSearch {
  share?: 1;
}
