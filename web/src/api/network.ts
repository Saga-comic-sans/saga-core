import { db } from "@/mocks/db";
import type { Hospital } from "@/mocks/types";
import { NotFoundError, respond } from "./util";

export function listHospitals(): Promise<Hospital[]> {
  return respond(() => db.hospitals.map((h) => (db.settings.offlineMode && h.status !== "local" ? { ...h, status: "offline" as const } : h)));
}

export function getHospital(id: string): Promise<Hospital> {
  return respond(() => {
    const h = db.hospitals.find((x) => x.id === id);
    if (!h) throw new NotFoundError("Hospital");
    return h;
  }, 150, 350);
}

export const hospitalName = (id: string) => db.hospitals.find((h) => h.id === id)?.name ?? id;
