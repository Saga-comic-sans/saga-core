import {
  BedIcon,
  BellIcon,
  BroadcastIcon,
  CheckCircleIcon,
  DropIcon,
  FileTextIcon,
  HeartbeatIcon,
  LightningIcon,
  ListBulletsIcon,
  PackageIcon,
  PillIcon,
  TreeStructureIcon,
  UserCheckIcon,
  UsersThreeIcon,
  WarningOctagonIcon,
  type Icon,
} from "@phosphor-icons/react";
import type { StatusTone } from "@/components/ui/badges";
import type { MessageKey } from "@/i18n";
import type { Danger, FlowKind, Hospital, RequestStatus, ResourceKind, Workflow } from "../types";

export const DANGERS = ["low", "medium", "high", "critical"] as const satisfies readonly Danger[];

export const DANGER: Record<Danger, { label: MessageKey; tone: StatusTone; answer: MessageKey; minutes: number }> = {
  low: { label: "workflows.danger.low", tone: "neutral", answer: "workflows.danger.lowAnswer", minutes: 1440 },
  medium: { label: "workflows.danger.medium", tone: "attention", answer: "workflows.danger.mediumAnswer", minutes: 240 },
  high: { label: "workflows.danger.high", tone: "attention", answer: "workflows.danger.highAnswer", minutes: 60 },
  critical: { label: "workflows.danger.critical", tone: "critical", answer: "workflows.danger.criticalAnswer", minutes: 10 },
};

export const REQUEST_STATUS: Record<RequestStatus, { label: MessageKey; tone: StatusTone }> = {
  pending: { label: "workflows.status.pending", tone: "attention" },
  queued: { label: "workflows.status.queued", tone: "attention" },
  accepted: { label: "workflows.status.accepted", tone: "good" },
  fulfilled: { label: "workflows.status.fulfilled", tone: "good" },
  declined: { label: "workflows.status.declined", tone: "neutral" },
  expired: { label: "workflows.status.expired", tone: "neutral" },
  escalated: { label: "workflows.status.escalated", tone: "critical" },
};

export const RESOURCE_KINDS = ["blood", "bed", "equipment", "pharmacy", "records", "staff"] as const satisfies readonly ResourceKind[];

export const RESOURCE_KIND: Record<ResourceKind, { label: MessageKey; icon: Icon }> = {
  bed: { label: "workflows.resource.bed", icon: BedIcon },
  equipment: { label: "workflows.resource.equipment", icon: HeartbeatIcon },
  blood: { label: "workflows.resource.blood", icon: DropIcon },
  pharmacy: { label: "workflows.resource.pharmacy", icon: PillIcon },
  records: { label: "workflows.resource.records", icon: FileTextIcon },
  staff: { label: "workflows.resource.staff", icon: UsersThreeIcon },
};

export const FLOW_KINDS = ["trigger", "executors", "data", "resource", "targets", "danger", "approval", "notify", "response"] as const satisfies readonly FlowKind[];

export const NODE_META: Record<FlowKind, { label: MessageKey; title: MessageKey; icon: Icon }> = {
  trigger: { label: "workflows.block.trigger", title: "workflows.block.triggerTitle", icon: LightningIcon },
  executors: { label: "workflows.block.executors", title: "workflows.block.executorsTitle", icon: UserCheckIcon },
  data: { label: "workflows.block.data", title: "workflows.block.dataTitle", icon: ListBulletsIcon },
  resource: { label: "workflows.block.resource", title: "workflows.block.resourceTitle", icon: PackageIcon },
  targets: { label: "workflows.block.targets", title: "workflows.block.targetsTitle", icon: BroadcastIcon },
  danger: { label: "workflows.block.danger", title: "workflows.block.dangerTitle", icon: WarningOctagonIcon },
  approval: { label: "workflows.block.approval", title: "workflows.block.approvalTitle", icon: CheckCircleIcon },
  notify: { label: "workflows.block.notify", title: "workflows.block.notifyTitle", icon: BellIcon },
  response: { label: "workflows.block.response", title: "workflows.block.responseTitle", icon: TreeStructureIcon },
};

/** This node's hospital: the one the network list marks local. */
export const selfHospital = (hospitals: Hospital[]): Hospital | undefined => hospitals.find((h) => h.status === "local");

/** A definition this node made; received ones are read-only here. */
export const isLocal = (w: Pick<Workflow, "definedBy">, hospitals: Hospital[]): boolean => selfHospital(hospitals)?.id === w.definedBy;

export const hospitalName = (hospitals: Hospital[], id: string): string => hospitals.find((h) => h.id === id)?.name ?? id;
