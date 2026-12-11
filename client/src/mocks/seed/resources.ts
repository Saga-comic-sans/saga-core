import { createRng, minutesAgo } from "../rng";
import type { DepartmentId, Resource } from "../types";

const DEPTS: DepartmentId[] = ["cardiology", "emergency", "icu", "pediatrics", "maternity", "surgery", "oncology"];
const WARD: Record<DepartmentId, string> = { cardiology: "Cardio B", emergency: "ER", icu: "ICU", pediatrics: "Peds A", maternity: "Post-natal", surgery: "Surgery A", oncology: "Onco ward" };

/** Beds, equipment, blood bank and pharmacy stock for every department. */
export function seedResources(): Resource[] {
  const r = createRng(424242);
  const out: Resource[] = [];
  for (const d of DEPTS) {
    const ward = WARD[d];
    const beds = d === "icu" ? 10 : d === "cardiology" ? 18 : 12;
    for (let i = 1; i <= beds; i++) {
      const code = `${String(i).padStart(2, "0")}${d === "cardiology" && i === 12 ? "B" : ""}`;
      const inUse = d === "icu" ? true : r.chance(0.74);
      const status = !inUse ? (r.chance(0.2) ? "reserved" : "available") : "in-use";
      out.push({
        id: `bed-${d}-${i}`,
        code: `BED-${ward.replace(/\s.*/, "").toUpperCase().slice(0, 4)}-${code}`,
        name: `Bed ${code}`,
        sub: status === "in-use" ? `Occupied since ${r.int(1, 9)} Dec` : status === "reserved" ? "Reserved for an incoming transfer" : `Cleaned at 0${r.int(7, 9)}:${r.pick(["10", "25", "40"])} · ready`,
        type: "bed",
        group: `Beds · ${ward}`,
        location: `${ward} · floor ${r.int(1, 3)}`,
        status,
        level: status === "in-use" ? 100 : 20,
        levelLabel: status === "in-use" ? "Occupied" : status === "reserved" ? "Held" : "Free",
        shared: status === "available" && r.chance(0.5),
        departmentId: d,
        updatedAt: minutesAgo(r.int(2, 300)),
      });
    }
    const eq: [string, string, Resource["status"], number, string, boolean][] = [
      ["Ventilator · Hamilton C3", "VEN", r.chance(0.5) ? "available" : "in-use", 20, "Idle", true],
      ["Defibrillator · Zoll R Series", "DEF", "ready", 100, "Battery 100%", false],
      ["ECG monitor · Philips MX450", "ECG", r.chance(0.4) ? "maintenance" : "in-use", 40, "Back 12 Dec", false],
      ["Infusion pump · B. Braun", "INF", "in-use", 80, "6 of 8 in use", false],
      ["Portable ultrasound · GE Vscan", "USG", "available", 20, "Idle", true],
    ];
    eq.forEach(([name, c, status, level, label, shared], i) => {
      out.push({
        id: `eq-${d}-${i}`,
        code: `${c}-${ward.slice(0, 2).toUpperCase()}-${String(i + 1).padStart(2, "0")}`,
        name,
        sub: status === "maintenance" ? "Calibration due" : shared ? "Offered to the network" : status === "ready" ? "Crash cart · checked today" : `${ward}`,
        type: "equipment",
        group: "Equipment",
        location: `${ward} · bay ${i + 2}`,
        status,
        level,
        levelLabel: status === "maintenance" ? label : status === "in-use" ? label : label,
        shared,
        departmentId: d,
        updatedAt: minutesAgo(r.int(5, 900)),
      });
    });
    const blood: [string, string, number, number, number][] = [
      ["O− packed red cells", "BB-ONEG", 8, 10, 40],
      ["A+ packed red cells", "BB-APOS", 22, 10, 80],
      ["O+ packed red cells", "BB-OPOS", 31, 12, 100],
      ["Platelets", "BB-PLT", 6, 4, 60],
      ["Fresh frozen plasma", "BB-FFP", 14, 6, 70],
    ];
    if (d === "cardiology" || d === "emergency" || d === "icu") {
      blood.forEach(([name, code, qty, threshold, level], i) => {
        const low = qty < threshold;
        out.push({
          id: `bb-${d}-${i}`,
          code: `${code}-${d.slice(0, 3).toUpperCase()}`,
          name,
          sub: low ? `Safety stock: ${threshold} units` : name === "Platelets" ? "Reserved for OR 3 at 14:00" : `First expiry ${r.int(14, 28)} Dec`,
          type: "blood",
          group: "Blood bank",
          location: `Blood bank · ${name === "Platelets" ? "agitator" : `fridge ${r.int(1, 2)}`}`,
          status: low ? "low" : name === "Platelets" ? "reserved" : "available",
          level,
          levelLabel: `${qty} units`,
          quantity: qty,
          threshold,
          shared: !low && name !== "Platelets",
          departmentId: d,
          updatedAt: minutesAgo(r.int(10, 120)),
        });
      });
    }
    const pharma: [string, number, number][] = [
      ["Enoxaparin 4000 IU", 140, 60],
      ["Amiodarone 150 mg", 36, 40],
      ["Furosemide 40 mg", 210, 80],
      ["Ceftriaxone 1 g", 96, 50],
      ["Morphine 10 mg", 22, 20],
    ];
    pharma.forEach(([name, qty, threshold], i) => {
      const low = qty < threshold;
      out.push({
        id: `ph-${d}-${i}`,
        code: `PH-${name.slice(0, 4).toUpperCase()}-${d.slice(0, 2).toUpperCase()}`,
        name,
        sub: low ? `Reorder point ${threshold} · reorder in 3 days` : `Reorder point ${threshold}`,
        type: "pharmacy",
        group: "Pharmacy",
        location: `Pharmacy · shelf ${String.fromCharCode(65 + i)}`,
        status: low ? "low" : "available",
        level: Math.min(100, Math.round((qty / (threshold * 2.5)) * 100)),
        levelLabel: `${qty} doses`,
        quantity: qty,
        threshold,
        shared: false,
        departmentId: d,
        updatedAt: minutesAgo(r.int(30, 2000)),
      });
    });
  }
  return out;
}
