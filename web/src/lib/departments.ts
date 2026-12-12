import { AmbulanceIcon, BabyCarriageIcon, BabyIcon, DnaIcon, HeartbeatIcon, HospitalIcon, PulseIcon, ScissorsIcon, type Icon } from "@phosphor-icons/react";
import type { DepartmentId } from "@/mocks/types";
import { useDepartmentNames } from "@/shared/stores/departments-store";

export const DEPT_ICON: Record<DepartmentId, Icon> = {
  cardiology: HeartbeatIcon,
  emergency: AmbulanceIcon,
  icu: PulseIcon,
  pediatrics: BabyIcon,
  maternity: BabyCarriageIcon,
  surgery: ScissorsIcon,
  oncology: DnaIcon,
};

export const deptIcon = (id: string): Icon => DEPT_ICON[id as DepartmentId] ?? HospitalIcon;

/** Name from the node's departments (loaded by the app shell); the id until then. */
export const deptName = (id: string) => useDepartmentNames.getState().names[id] ?? id;
