import { db } from "@/mocks/db";
import type { DepartmentId } from "@/mocks/types";
import { fullName } from "@/shared/lib/patient";
import { respond } from "./util";

export interface SearchHit {
  id: string;
  group: "Patients" | "Records & results" | "Across the network" | "Resources" | "Workflows";
  title: string;
  detail: string;
  href: string;
  kind: "patient" | "record" | "hospital" | "resource" | "workflow" | "remote";
}

/** ⌘K search across this node and the records other hospitals share with it. */
export function search(q: string, dept: DepartmentId): Promise<SearchHit[]> {
  return respond(() => {
    const s = q.toLowerCase().trim();
    if (!s) return [];
    const hits: SearchHit[] = [];
    const pts = db.patients.filter((p) => [fullName(p), p.mrn, p.cnas].some((v) => v.toLowerCase().includes(s)));
    pts.sort((a, b) => Number(b.departmentId === dept) - Number(a.departmentId === dept));
    for (const p of pts.slice(0, 4)) hits.push({ id: p.id, group: "Patients", title: fullName(p), detail: `MRN ${p.mrn} · ${p.ward}${p.bed ? ` · ${p.bed}` : ""}`, href: `/patients/${p.id}`, kind: "patient" });
    for (const p of pts.slice(0, 2)) hits.push({ id: `${p.id}-rec`, group: "Records & results", title: `Medical record · ${fullName(p)}`, detail: `Edited ${p.events[1] ? "recently" : "today"} by ${db.staff.find((x) => x.id === p.attendingId)?.name ?? "the attending"}`, href: `/patients/${p.id}`, kind: "record" });
    if (pts[0]) {
      for (const h of db.hospitals.filter((h) => h.status !== "local").slice(0, 2)) hits.push({ id: `${h.id}-${pts[0].id}`, group: "Across the network", title: `${fullName(pts[0])} at ${h.name}`, detail: h.status === "offline" ? "Request access · offline node" : "Shared read-only · admission 2024", href: "/network", kind: "remote" });
    }
    for (const h of db.hospitals.filter((h) => h.name.toLowerCase().includes(s) || h.city.toLowerCase().includes(s)).slice(0, 3)) hits.push({ id: h.id, group: "Across the network", title: h.name, detail: `${h.node} · ${h.status}`, href: `/network?h=${h.id}`, kind: "hospital" });
    for (const r of db.resources.filter((r) => r.departmentId === dept && r.name.toLowerCase().includes(s)).slice(0, 3)) hits.push({ id: r.id, group: "Resources", title: r.name, detail: `${r.code} · ${r.levelLabel}`, href: "/resources", kind: "resource" });
    for (const w of db.workflows.filter((w) => w.title.toLowerCase().includes(s)).slice(0, 3)) hits.push({ id: w.id, group: "Workflows", title: w.title, detail: `${w.code} · ${w.danger}`, href: `/workflows/${w.id}`, kind: "workflow" });
    return hits;
  }, 120, 260);
}
