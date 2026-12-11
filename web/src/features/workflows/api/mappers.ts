import type { components } from "@/shared/api/schema.gen";
import type { Workflow } from "../types";

type WireWorkflow = components["schemas"]["Workflow"];

export const toWorkflow = ({ targets, version, publishedVersion, ...w }: WireWorkflow): Workflow => ({
  ...w,
  targets: targets.length ? targets : "all",
  version: publishedVersion,
  rowVersion: version,
});

export const fromWorkflow = ({ targets, version, rowVersion, ...w }: Workflow): WireWorkflow => ({
  ...w,
  targets: targets === "all" ? [] : targets,
  version: rowVersion,
  publishedVersion: version,
});
