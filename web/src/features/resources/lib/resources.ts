import { BedIcon, DropIcon, HeartbeatIcon, PillIcon, type Icon } from "@phosphor-icons/react";
import type { StatusTone } from "@/components/ui/badges";
import type { MessageKey } from "@/i18n";
import type { ResourceStatus, ResourceTab, ResourceType } from "../types";

export const RESOURCE_STATUS: Record<ResourceStatus, { label: MessageKey; tone: StatusTone }> = {
  available: { label: "resources.status.available", tone: "good" },
  ready: { label: "resources.status.ready", tone: "good" },
  "in-use": { label: "resources.status.inUse", tone: "attention" },
  maintenance: { label: "resources.status.maintenance", tone: "attention" },
  reserved: { label: "resources.status.reserved", tone: "neutral" },
  "on-loan": { label: "resources.status.onLoan", tone: "neutral" },
  low: { label: "resources.status.low", tone: "critical" },
};

export const RESOURCE_ICON: Record<ResourceType, Icon> = { bed: BedIcon, equipment: HeartbeatIcon, blood: DropIcon, pharmacy: PillIcon };

export const RESOURCE_TAB_LABEL: Record<ResourceTab, MessageKey> = {
  all: "resources.tab.all",
  bed: "resources.tab.bed",
  equipment: "resources.tab.equipment",
  blood: "resources.tab.blood",
  pharmacy: "resources.tab.pharmacy",
};
