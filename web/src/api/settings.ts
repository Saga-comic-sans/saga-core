import { db } from "@/mocks/db";
import type { Staff } from "@/mocks/types";
import { respond } from "./util";

// Still read by the pages that run on mocks (patients, records): their attending ids are mock staff ids.
export function listStaff(): Promise<Staff[]> {
  return respond(() => db.staff);
}
