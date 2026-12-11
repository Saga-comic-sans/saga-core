import { AmbulanceIcon, BabyCarriageIcon, BabyIcon, DnaIcon, HeartbeatIcon, PulseIcon, ScissorsIcon, type Icon } from "@phosphor-icons/react";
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

export const deptName = (id: DepartmentId) => departments.find((d) => d.id === id)?.name ?? id;
export { departments };
