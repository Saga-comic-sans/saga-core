import { commit, db, logAudit } from "@/mocks/db";
import type { DepartmentId, Resource, ResourceType } from "@/mocks/types";
import { NotFoundError, respond } from "./util";

export interface ResourceSummary {
  items: Resource[];
  kpis: { bedsFree: number; bedsTotal: number; ventilatorsFree: number; ventilatorsTotal: number; oNeg: number; oNegThreshold: number; shared: number; onLoan: number };
}

export function listResources(dept: DepartmentId): Promise<ResourceSummary> {
  return respond(() => {
    const items = db.resources.filter((r) => r.departmentId === dept);
    const beds = items.filter((r) => r.type === "bed");
    const vents = db.resources.filter((r) => r.name.startsWith("Ventilator"));
    const oNeg = items.find((r) => r.name.startsWith("O−")) ?? db.resources.find((r) => r.name.startsWith("O−"))!;
    return {
      items,
      kpis: {
        bedsFree: beds.filter((b) => b.status === "available").length,
        bedsTotal: beds.length,
        ventilatorsFree: vents.filter((v) => v.status === "available").length,
        ventilatorsTotal: vents.length,
        oNeg: oNeg.quantity ?? 0,
        oNegThreshold: oNeg.threshold ?? 10,
        shared: items.filter((r) => r.shared).length,
        onLoan: items.filter((r) => r.status === "on-loan").length + 2,
      },
    };
  });
}

export function setShared(id: string, shared: boolean): Promise<Resource> {
  return respond(() => {
    const r = db.resources.find((x) => x.id === id);
    if (!r) throw new NotFoundError("Resource");
    r.shared = shared;
    r.updatedAt = new Date().toISOString();
    logAudit(shared ? "offered to the network" : "withdrew from the network", r.name);
    commit();
    return r;
  }, 150, 350);
}

export function updateResource(id: string, patch: Partial<Pick<Resource, "status" | "quantity" | "location" | "sub">>): Promise<Resource> {
  return respond(() => {
    const r = db.resources.find((x) => x.id === id);
    if (!r) throw new NotFoundError("Resource");
    Object.assign(r, patch);
    if (patch.quantity !== undefined && r.threshold) {
      r.status = patch.quantity < r.threshold ? "low" : "available";
      r.levelLabel = `${patch.quantity} ${r.type === "blood" ? "units" : "doses"}`;
      r.level = Math.min(100, Math.round((patch.quantity / (r.threshold * 2.5)) * 100));
    }
    r.updatedAt = new Date().toISOString();
    logAudit("updated", r.name);
    commit();
    return r;
  }, 200, 400);
}

export interface NewResource {
  name: string;
  type: ResourceType;
  location: string;
  quantity?: number;
  departmentId: DepartmentId;
}

export function createResource(input: NewResource): Promise<Resource> {
  return respond(() => {
    const groups: Record<ResourceType, string> = { bed: "Beds · new", equipment: "Equipment", blood: "Blood bank", pharmacy: "Pharmacy" };
    const r: Resource = {
      id: `res-${Date.now()}`,
      code: `${input.type.slice(0, 3).toUpperCase()}-${String(Date.now()).slice(-4)}`,
      name: input.name,
      sub: "Added on node-03",
      type: input.type,
      group: groups[input.type],
      location: input.location,
      status: "available",
      level: input.type === "bed" || input.type === "equipment" ? 20 : 60,
      levelLabel: input.quantity ? `${input.quantity} ${input.type === "blood" ? "units" : "doses"}` : "Free",
      quantity: input.quantity,
      shared: false,
      departmentId: input.departmentId,
      updatedAt: new Date().toISOString(),
    };
    db.resources.push(r);
    logAudit("added", r.name);
    commit();
    return r;
  }, 400, 800);
}
