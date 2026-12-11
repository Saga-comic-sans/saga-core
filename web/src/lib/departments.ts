import { AmbulanceIcon, BabyCarriageIcon, BabyIcon, DnaIcon, HeartbeatIcon, HospitalIcon, PulseIcon, ScissorsIcon, type Icon } from "@phosphor-icons/react";
import type { DepartmentId } from "@/mocks/types";
import { departments } from "@/mocks/seed/network";

export const DEPT_ICON: Record<DepartmentId, Icon> = {
  cardiology: HeartbeatIcon,
  emergency: AmbulanceIcon,
  icu: PulseIcon,
  pediatrics: BabyIcon,
  maternity: BabyCarriageIcon,
  surgery: ScissorsIcon,
  oncology: DnaIcon,
};

/** Icon of a department id from the node; departments the app does not know get a generic one. */
export const deptIcon = (id: string): Icon => DEPT_ICON[id as DepartmentId] ?? HospitalIcon;

export const deptName = (id: DepartmentId) => departments.find((d) => d.id === id)?.name ?? id;
export { departments };
