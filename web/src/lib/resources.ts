import { BedIcon, DropIcon, HeartbeatIcon, PillIcon, type Icon } from "@phosphor-icons/react";
import type { ResourceStatus, ResourceType } from "@/mocks/types";
import type { StatusTone } from "@/components/ui/badges";

export const RESOURCE_STATUS: Record<ResourceStatus, { label: string; tone: StatusTone }> = {
  available: { label: "Available", tone: "good" },
  ready: { label: "Ready", tone: "good" },
  "in-use": { label: "In use", tone: "attention" },
  maintenance: { label: "Maintenance", tone: "attention" },
  reserved: { label: "Reserved", tone: "neutral" },
  "on-loan": { label: "On loan", tone: "neutral" },
  low: { label: "Low stock", tone: "critical" },
};

export const RESOURCE_ICON: Record<ResourceType, Icon> = { bed: BedIcon, equipment: HeartbeatIcon, blood: DropIcon, pharmacy: PillIcon };
export const RESOURCE_TYPES: { id: ResourceType | "all"; label: string }[] = [
  { id: "all", label: "All" },
  { id: "bed", label: "Beds" },
  { id: "equipment", label: "Equipment" },
  { id: "blood", label: "Blood bank" },
  { id: "pharmacy", label: "Pharmacy" },
];
