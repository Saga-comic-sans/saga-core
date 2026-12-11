import type { Db } from "./db";
import type { AssistantSource, DepartmentId, Patient } from "./types";

/**
 * The mock assistant. It answers from node-03's own data with plain rules,
 * the way the real one is grounded: every answer cites the rows it used.
 * Text uses a tiny markdown subset: "- " bullets and **bold**.
 */
export interface Answer {
  text: string;
  sources: AssistantSource[];
}

const has = (q: string, re: RegExp) => re.test(q);
const name = (p: Patient) => `${p.firstName} ${p.lastName}`;
const age = (dob: string) => Math.floor((Date.now() - new Date(dob).getTime()) / 31_557_600_000);
const DEPT: Record<DepartmentId, string> = { cardiology: "Cardiology", emergency: "Emergency", icu: "Intensive care", pediatrics: "Pediatrics", maternity: "Maternity", surgery: "Surgery", oncology: "Oncology" };
const patientSource = (p: Patient): AssistantSource => ({ kind: "patient", id: p.id, label: name(p), sub: `MRN ${p.mrn} · ${p.ward}` });
const plain = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim();

function findPatient(db: Db, q: string, dept: DepartmentId, patientId?: string): Patient | undefined {
  const mrn = q.match(/\b\d{4}-\d{4}\b/)?.[0];
  if (mrn) return db.patients.find((p) => p.mrn === mrn);
  const lower = q.toLowerCase();
  const byName = db.patients
    .filter((p) => lower.includes(p.lastName.toLowerCase()) && p.lastName.length > 3)
    .sort((a, b) => Number(b.departmentId === dept) - Number(a.departmentId === dept) || Number(lower.includes(b.firstName.toLowerCase())) - Number(lower.includes(a.firstName.toLowerCase())));
  if (byName[0]) return byName[0];
  return patientId ? db.patients.find((p) => p.id === patientId) : undefined;
}

function aboutPatient(p: Patient, q: string): Answer {
  const head = `**${name(p)}**, ${age(p.dob)} ${p.sex}, MRN ${p.mrn} · ${p.ward}${p.bed ? `, bed ${p.bed}` : ""}. Status: ${p.status}.`;
  const allergies = p.allergies.length ? p.allergies.join(", ") : "none recorded";
  const abnormal = p.vitals.filter((v) => v.state !== "normal");
  const vitals = (abnormal.length ? abnormal : p.vitals.slice(0, 3)).map((v) => `${v.label} ${v.value}${v.unit ? ` ${v.unit}` : ""}${v.state !== "normal" ? ` (${v.state})` : ""}`);
  const meds = p.medications.map((m) => `${m.name} ${m.dose}, ${m.frequency}`);
  const plan = plain(p.recordHtml).match(/Plan:[^.]*\./)?.[0];
  let text: string;
  if (has(q, /allerg/i)) text = `${head}\n\nAllergies: **${allergies}**.${p.allergies.length ? "\nThe record shows an alert banner, and prescriptions that conflict are blocked." : ""}`;
  else if (has(q, /medic|drug|treat|prescri|traitement/i)) text = `${head}\n\nCurrent medications:\n${meds.map((m) => `- ${m}`).join("\n") || "- none"}`;
  else if (has(q, /vital|bp|pressure|heart rate|spo2|constante/i)) text = `${head}\n\nLatest vitals:\n${p.vitals.map((v) => `- ${v.label}: ${v.value}${v.unit ? ` ${v.unit}` : ""} (range ${v.range})${v.state !== "normal" ? ` · **${v.state}**` : ""}`).join("\n")}`;
  else
    text = [
      head,
      "",
      `Admitted ${new Date(p.admittedAt).toLocaleDateString("en-GB", { day: "numeric", month: "short" })} for ${p.reason.toLowerCase()}. Working diagnosis: ${p.diagnosis.label} (${p.diagnosis.code}).`,
      `- Allergies: ${p.allergies.length ? `**${allergies}**` : allergies}`,
      `- Vitals: ${vitals.join(" · ")}`,
      `- Medications: ${meds.join(" · ") || "none"}`,
      plan ? `\n${plan}` : "",
    ].join("\n");
  return { text: text.trim(), sources: [patientSource(p)] };
}

export function answer(db: Db, question: string, ctx: { dept: DepartmentId; patientId?: string }): Answer {
  const q = question.trim();
  const { dept } = ctx;
  const deptName = DEPT[dept];

  const network = has(q, /network|other hospital|nearest|réseau|elsewhere|transfer/i);

  if (has(q, /\bblood\b|sang|o[−-]|o neg|platelet|plasma|transfus/i)) {
    // The blood bank is hospital-wide; departments without their own stock see Cardiology's.
    const own = db.resources.filter((r) => r.type === "blood" && r.departmentId === dept);
    const rows = own.length ? own : db.resources.filter((r) => r.type === "blood" && r.departmentId === "cardiology");
    const low = rows.filter((r) => r.status === "low");
    const donors = db.hospitals.filter((h) => h.status === "online" || h.status === "syncing").sort((a, b) => b.oNegUnits - a.oNegUnits).slice(0, 3);
    return {
      text: [
        `Blood bank stock seen from ${deptName}:`,
        ...rows.map((r) => `- ${r.name}: **${r.levelLabel}**${r.status === "low" ? ` · below safety stock of ${r.threshold}` : ""}`),
        low.length ? `\n${low.map((r) => r.name).join(" and ")} ${low.length > 1 ? "are" : "is"} low. Hospitals with the most O− units right now: ${donors.map((h) => `${h.name} (${h.oNegUnits})`).join(", ")}. You can ask them with the **Blood transfer request** workflow.` : "\nNo blood product is below its safety stock.",
      ].join("\n"),
      sources: [...rows.map((r) => ({ kind: "resource" as const, id: r.id, label: r.name, sub: `${r.code} · ${r.location}` })), ...(low.length ? donors.map((h) => ({ kind: "hospital" as const, id: h.id, label: h.name, sub: `${h.oNegUnits} O− units · ${h.node}` })) : [])],
    };
  }

  if (has(q, /\bbeds?\b|\blits?\b|capacity|occupancy|room/i)) {
    if (network) {
      const hs = db.hospitals.filter((h) => h.status !== "local" && h.status !== "offline").sort((a, b) => b.beds.free - a.beds.free);
      return {
        text: [`Free beds in the network (online hospitals only):`, ...hs.map((h) => `- ${h.name}: **${h.beds.free}** free of ${h.beds.total}`), `\n${db.hospitals.filter((h) => h.status === "offline").map((h) => h.name).join(", ") || "No hospital"} is offline, so its numbers are not current.`].join("\n"),
        sources: hs.map((h) => ({ kind: "hospital" as const, id: h.id, label: h.name, sub: `${h.beds.free}/${h.beds.total} free · ${h.node}` })),
      };
    }
    const beds = db.resources.filter((r) => r.type === "bed" && r.departmentId === dept);
    const free = beds.filter((r) => r.status === "available");
    const held = beds.filter((r) => r.status === "reserved");
    const wards = [...new Set(beds.map((b) => b.group.replace("Beds · ", "")))];
    return {
      text: [
        `${deptName} has **${free.length} free beds** out of ${beds.length}${held.length ? `, plus ${held.length} held for incoming transfers` : ""}.`,
        ...wards.map((w) => {
          const inWard = beds.filter((b) => b.group.endsWith(w));
          return `- ${w}: ${inWard.filter((b) => b.status === "available").length} free of ${inWard.length}`;
        }),
        free.length ? `\nFirst free: ${free.slice(0, 4).map((b) => b.name).join(", ")}.` : "\nAsk the network for a bed with the **Bed transfer** workflow.",
      ].join("\n"),
      sources: free.slice(0, 6).map((b) => ({ kind: "resource" as const, id: b.id, label: b.name, sub: `${b.location} · ${b.sub}` })),
    };
  }

  if (has(q, /ventilat|equipment|monitor|scanner|dialys|defib|machine/i)) {
    const eq = db.resources.filter((r) => r.type === "equipment" && r.departmentId === dept);
    return {
      text: [`Equipment in ${deptName}:`, ...eq.map((r) => `- ${r.name}: ${r.status.replace("-", " ")}${r.loanedTo ? ` (on loan to ${r.loanedTo})` : ""}${r.shared ? " · shared with the network" : ""}`)].join("\n"),
      sources: eq.map((r) => ({ kind: "resource" as const, id: r.id, label: r.name, sub: `${r.code} · ${r.location}` })),
    };
  }

  if (has(q, /request|demande|incoming|pending|asked us/i)) {
    const pending = db.requests.filter((r) => r.status === "pending");
    const hn = (id: string) => db.hospitals.find((h) => h.id === id)?.name ?? id;
    return {
      text: pending.length
        ? [`**${pending.length} requests** are waiting:`, ...pending.map((r) => `- ${r.direction === "incoming" ? `From ${hn(r.fromHospitalId)}` : `To ${r.toHospitalIds.map(hn).join(", ")}`}: ${r.title} · ${r.danger}`), "\nOpen Workflows › Incoming to answer them."].join("\n")
        : "There are no pending requests in either direction.",
      sources: pending.map((r) => ({ kind: "request" as const, id: r.id, label: r.title, sub: `${r.direction} · ${r.danger}` })),
    };
  }

  if (has(q, /offline|online|\bsync|\bnodes?\b|hospitals?\b|network/i)) {
    const hs = db.hospitals;
    return {
      text: [`${hs.filter((h) => h.status === "online").length} of ${hs.length - 1} partner hospitals are online.`, ...hs.filter((h) => h.status !== "local").map((h) => `- ${h.name} (${h.node}): **${h.status}**${h.status === "syncing" ? ` ${h.syncProgress ?? 0}%` : h.status === "offline" ? `, last seen ${Math.round(h.lastSyncMin / 60)} h ago` : `, ${h.latencyMs ?? 0} ms`}`), "\nnode-03 keeps working when a link is down; changes for that hospital are queued."].join("\n"),
      sources: hs.filter((h) => h.status !== "local").map((h) => ({ kind: "hospital" as const, id: h.id, label: h.name, sub: `${h.node} · ${h.status}` })),
    };
  }

  const patient = findPatient(db, q, dept, ctx.patientId);
  if (patient) return aboutPatient(patient, q);

  if (has(q, /critical|critique|sickest|urgent|unstable|worst/i)) {
    const crit = db.patients.filter((p) => p.departmentId === dept && p.status === "critical");
    return {
      text: crit.length ? [`**${crit.length} critical patients** in ${deptName}:`, ...crit.slice(0, 8).map((p) => `- ${name(p)}, ${age(p.dob)} · ${p.diagnosis.label} · ${p.ward}${p.bed ? ` bed ${p.bed}` : ""}`)].join("\n") : `No patient is critical in ${deptName} right now.`,
      sources: crit.slice(0, 8).map(patientSource),
    };
  }

  if (has(q, /how many|count|census|admitted|patients/i)) {
    const ps = db.patients.filter((p) => p.departmentId === dept);
    const by = (s: string) => ps.filter((p) => p.status === s).length;
    return {
      text: `${deptName} has **${ps.length} patients** on node-03: ${by("admitted")} admitted, ${by("critical")} critical, ${by("observation")} in observation, ${by("outpatient")} outpatients and ${by("discharged")} discharged.`,
      sources: [],
    };
  }

  return {
    text: ["I answer from the data on node-03. Try asking:", "- Summarise Amina Belkacem", "- How many free beds do we have?", "- Is our O− stock low?", "- Which hospitals are offline?", "- What requests are pending?"].join("\n"),
    sources: [],
  };
}

/** A short thread title from the first question. */
export function titleFor(q: string) {
  const t = q.trim().replace(/\s+/g, " ").replace(/[?.!]+$/, "");
  const c = t.charAt(0).toUpperCase() + t.slice(1);
  return c.length > 48 ? `${c.slice(0, 46)}…` : c;
}
