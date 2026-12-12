import { BedIcon, DropIcon, FileTextIcon, HeartbeatIcon, PillIcon, TreeStructureIcon, UsersThreeIcon, type Icon } from "@phosphor-icons/react";
import type { Danger, RequestStatus, Workflow } from "@/features/workflows";
import type { StatusTone } from "@/components/ui/badges";
import type { MessageKey } from "@/i18n";

export const DANGER: Record<Danger, { label: string; tone: StatusTone; answer: string }> = {
  low: { label: "Low", tone: "neutral", answer: "Routine. Answer within 24 h." },
  medium: { label: "Medium", tone: "attention", answer: "Answer within 4 h." },
  high: { label: "High", tone: "attention", answer: "Answer within 1 h. Paged on call." },
  critical: { label: "Critical", tone: "critical", answer: "Answer within 10 min, then escalate." },
};

export const REQUEST_STATUS: Record<RequestStatus, { label: string; tone: StatusTone }> = {
  pending: { label: "Waiting", tone: "attention" },
  queued: { label: "Queued", tone: "attention" },
  escalated: { label: "Escalated", tone: "critical" },
  cancelled: { label: "Not needed", tone: "neutral" },
  accepted: { label: "Accepted", tone: "good" },
  fulfilled: { label: "Fulfilled", tone: "good" },
  declined: { label: "Declined", tone: "neutral" },
  expired: { label: "Expired", tone: "neutral" },
};

export const RESOURCE_KIND_ICON: Record<Workflow["resourceType"], Icon> = { bed: BedIcon, equipment: HeartbeatIcon, blood: DropIcon, pharmacy: PillIcon, records: FileTextIcon, staff: UsersThreeIcon, model: TreeStructureIcon };

/** Every resource type a workflow can ask for, in the order the builder lists them. */
export const RESOURCE_KIND_LABEL: Record<Workflow["resourceType"], MessageKey> = {
  blood: "workflows.resourceType.blood",
  bed: "workflows.resourceType.bed",
  equipment: "workflows.resourceType.equipment",
  pharmacy: "workflows.resourceType.pharmacy",
  records: "workflows.resourceType.records",
  staff: "workflows.resourceType.staff",
  model: "workflows.resourceType.model",
};

export const targetsLabel = (w: Pick<Workflow, "targets">) => (w.targets === "all" ? "All hospitals" : `${w.targets.length} hospital${w.targets.length > 1 ? "s" : ""}`);
