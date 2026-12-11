import { commit, db, logAudit } from "@/mocks/db";
import { defaultNodes } from "@/mocks/seed/workflows";
import type { NetworkRequest, RequestStatus, Workflow } from "@/mocks/types";
import { NotFoundError, respond } from "./util";

export function listWorkflows(): Promise<Workflow[]> {
  return respond(() => [...db.workflows].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt)));
}

export function getWorkflow(id: string): Promise<Workflow> {
  return respond(() => {
    const w = db.workflows.find((x) => x.id === id);
    if (!w) throw new NotFoundError("Workflow");
    return w;
  }, 350, 700);
}

export function saveWorkflow(w: Workflow, publish = false): Promise<Workflow> {
  return respond(() => {
    const i = db.workflows.findIndex((x) => x.id === w.id);
    const next: Workflow = { ...w, updatedAt: new Date().toISOString(), status: publish ? "active" : w.status, version: publish ? w.version + 1 : w.version };
    if (i >= 0) db.workflows[i] = next;
    else db.workflows.unshift(next);
    logAudit(publish ? "published" : "saved", `${next.title} (${next.code} v${next.version})`);
    commit();
    return next;
  }, 350, 700);
}

export function createWorkflowDraft(): Promise<Workflow> {
  return respond(() => {
    const n = Math.max(...db.workflows.map((w) => Number(w.code.slice(3)))) + 1;
    const w: Workflow = {
      id: `wf-${String(n).padStart(3, "0")}`,
      code: `WF-${String(n).padStart(3, "0")}`,
      title: "Untitled workflow",
      description: "Describe when hospitals should use this request.",
      danger: "medium",
      resource: "Beds",
      resourceType: "bed",
      targets: "all",
      nearestFirst: true,
      maxResponders: 3,
      roles: ["Attending physician"],
      fields: [{ id: "mrn", label: "Patient MRN", type: "text", required: true }],
      responseMinutes: 240,
      escalate: false,
      escalateTo: "Network coordinator",
      notifySms: false,
      banner: false,
      status: "draft",
      definedBy: db.user.name,
      updatedAt: new Date().toISOString(),
      runs: 0,
      version: 0,
      nodes: defaultNodes(),
    };
    db.workflows.unshift(w);
    commit();
    return w;
  }, 300, 600);
}

export function setWorkflowStatus(id: string, status: Workflow["status"]): Promise<Workflow> {
  return respond(() => {
    const w = db.workflows.find((x) => x.id === id);
    if (!w) throw new NotFoundError("Workflow");
    w.status = status;
    logAudit(status === "archived" ? "archived" : "restored", w.title);
    commit();
    return w;
  }, 200, 400);
}

/** Launch a workflow: creates an outgoing request to its target hospitals. */
export function executeWorkflow(id: string, values: Record<string, string>, targets?: string[]): Promise<NetworkRequest> {
  return respond(() => {
    const w = db.workflows.find((x) => x.id === id);
    if (!w) throw new NotFoundError("Workflow");
    const to = targets?.length ? targets : w.targets === "all" ? db.hospitals.filter((h) => h.status !== "local").map((h) => h.id) : w.targets;
    const now = Date.now();
    const req: NetworkRequest = {
      id: `rq-${now}`,
      workflowId: w.id,
      title: `${w.title}${values.units ? ` · ${values.units} units` : ""}${values.blood ? ` ${values.blood}` : ""}`,
      detail: `${w.title} · sent to ${to.length} hospital${to.length > 1 ? "s" : ""}`,
      danger: w.danger,
      direction: "outgoing",
      fromHospitalId: "alger",
      toHospitalIds: to,
      status: "pending",
      createdAt: new Date(now).toISOString(),
      dueAt: new Date(now + w.responseMinutes * 60_000).toISOString(),
      values,
    };
    db.requests.unshift(req);
    w.runs += 1;
    logAudit("launched", `${w.title} to ${to.length} hospitals`);
    commit();
    // A partner answers a few seconds later, like a real node would.
    setTimeout(() => {
      const r = db.requests.find((x) => x.id === req.id);
      if (r && r.status === "pending") {
        r.status = "accepted";
        r.responder = db.hospitals.find((h) => h.id === to[0])?.name ?? "Partner hospital";
        r.respondedAt = new Date().toISOString();
        db.notifications.unshift({ id: `n-${Date.now()}`, kind: "request", title: `${r.responder} accepted your request`, body: r.title, at: r.respondedAt, read: false, href: "/workflows?tab=outgoing" });
        commit();
        window.dispatchEvent(new CustomEvent("saga:sync"));
      }
    }, 6000);
    return req;
  }, 500, 900);
}

export function listRequests(): Promise<NetworkRequest[]> {
  return respond(() => [...db.requests].sort((a, b) => b.createdAt.localeCompare(a.createdAt)));
}

export function respondToRequest(id: string, status: Extract<RequestStatus, "accepted" | "declined">, note?: string): Promise<NetworkRequest> {
  return respond(() => {
    const r = db.requests.find((x) => x.id === id);
    if (!r) throw new NotFoundError("Request");
    r.status = status;
    r.responder = db.user.name;
    r.respondedAt = new Date().toISOString();
    if (note) r.values = { ...r.values, response: note };
    logAudit(status, r.title);
    commit();
    return r;
  }, 400, 800);
}
