import type { components } from "@/shared/api/schema.gen";
import { PAGE_SIZE } from "../lib/patients";
import type { PatientPage } from "../types";

export const toPatientPage = (wire: components["schemas"]["PatientPage"]): PatientPage => ({
  ...wire,
  pageCount: Math.max(1, Math.ceil(wire.total / PAGE_SIZE)),
});

export const toAttendings = (staff: components["schemas"]["Staff"][]) => {
  const doctors = staff.filter((s) => !s.pending && (s.role === "Attending physician" || s.role === "Resident"));
  return doctors.length ? doctors : staff.filter((s) => !s.pending);
};
