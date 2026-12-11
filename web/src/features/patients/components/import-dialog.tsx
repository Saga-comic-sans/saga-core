import { useMemo, useState } from "react";
import { DropZone, FileTrigger, Button as AriaButton } from "react-aria-components";
import { CheckCircleIcon, DownloadSimpleIcon, FileCsvIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/overlays";
import { MarkSpinner } from "@/components/brand/loader";
import { useDepartment } from "@/stores/ui";
import { deptName } from "@/lib/departments";
import { cx } from "@/lib/cx";
import { isApiError } from "@/shared/api/errors";
import { downloadCsv } from "@/shared/lib/download";
import { useMe } from "../api/queries";
import { useImportPatients } from "../api/mutations";
import { parseCsv } from "../lib/csv";
import { wardsOf } from "../lib/patients";
import type { NewPatient } from "../types";

type Field = "firstName" | "lastName" | "sex" | "dob" | "bloodType" | "ward" | "bed" | "reason" | "allergies" | "cnas";

// Header aliases (en/fr). First name is matched before last name because "prénom" contains "nom".
const ALIASES: [Field, RegExp][] = [
  ["firstName", /first|pr[ée]nom|given/i],
  ["lastName", /last|^nom|surname|family/i],
  ["sex", /^sex|sexe|gender/i],
  ["dob", /birth|dob|naissance/i],
  ["bloodType", /blood|groupe|sang/i],
  ["ward", /ward|service|unit/i],
  ["bed", /^bed|^lit/i],
  ["reason", /reason|motif|complaint/i],
  ["allergies", /allerg/i],
  ["cnas", /cnas|insurance|assurance/i],
];

const SAMPLE = [
  ["First name", "Last name", "Sex", "Date of birth", "Blood type", "Ward", "Bed", "Reason", "Allergies", "CNAS"],
  ["Nour", "Hamidi", "F", "1961-04-18", "A+", "Cardio A", "04", "Palpitations", "", "61 0418 2213 07"],
  ["Rachid", "Bouzid", "M", "12/09/1954", "O+", "Cardio B", "09", "Chest pain at rest", "Aspirin", "54 0912 7781 16"],
  ["Imene", "Cherifi", "F", "1979-01-30", "B+", "Cardio A", "", "Syncope", "", "79 0130 4410 02"],
  ["Walid", "", "M", "1990-07-02", "O-", "Cardio B", "11", "Dyspnoea", "", ""],
  ["Fatma", "Zerrouki", "F", "1948-11-23", "AB+", "Cardio B", "14", "Heart failure follow-up", "Iodine; Latex", "48 1123 0098 31"],
  ["Hocine", "Mebarki", "M", "1966-02-14", "A-", "Cardio A", "07", "Atrial fibrillation", "", "66 0214 6620 09"],
];

interface Row {
  line: number;
  data: Partial<Record<Field, string>>;
  errors: string[];
}

function toIsoDate(v: string) {
  const m = v.trim().match(/^(\d{1,2})\/(\d{1,2})\/(\d{4})$/);
  const iso = m ? `${m[3]}-${m[2].padStart(2, "0")}-${m[1].padStart(2, "0")}` : v.trim();
  return /^\d{4}-\d{2}-\d{2}$/.test(iso) && !Number.isNaN(Date.parse(iso)) ? iso : null;
}

function readRows(table: string[][]): { rows: Row[]; mapped: Field[] } {
  const [head = [], ...body] = table;
  const cols: (Field | null)[] = head.map((h) => {
    const hit = ALIASES.find(([, re]) => re.test(h.trim()));
    return hit ? hit[0] : null;
  });
  const rows = body.map((cells, i) => {
    const data: Row["data"] = {};
    cols.forEach((f, j) => {
      if (f && cells[j]?.trim()) data[f] = cells[j].trim();
    });
    const errors: string[] = [];
    if (!data.firstName) errors.push("first name missing");
    if (!data.lastName) errors.push("last name missing");
    if (data.sex && !/^[FM]$/i.test(data.sex)) errors.push(`sex “${data.sex}” is not F or M`);
    if (!data.dob) errors.push("date of birth missing");
    else if (!toIsoDate(data.dob)) errors.push(`date “${data.dob}” not understood`);
    return { line: i + 2, data, errors };
  });
  return { rows, mapped: cols.filter((c): c is Field => !!c) };
}

/** CSV admission import (ports the old "upload" flow): file → review → import. */
export function ImportDialog({ isOpen, onOpenChange }: { isOpen: boolean; onOpenChange: (o: boolean) => void }) {
  const dept = useDepartment((s) => s.dept);
  const { data: me } = useMe();
  const run = useImportPatients();
  const [file, setFile] = useState<{ name: string; table: string[][] } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const parsed = useMemo(() => (file ? readRows(file.table) : null), [file]);
  const valid = parsed?.rows.filter((r) => !r.errors.length) ?? [];
  // The node checks every row and refuses the whole file (422 `rows.<i>.<field>`, i = index of the sent row).
  const refused = isApiError(run.error, 422) ? (run.error.fields ?? {}) : {};
  const nodeErrors = (line: number) => {
    const i = valid.findIndex((r) => r.line === line);
    const prefix = `rows.${i}.`;
    return i < 0 ? [] : Object.entries(refused).filter(([k]) => k.startsWith(prefix)).map(([k, m]) => `${k.slice(prefix.length)}: ${m}`);
  };
  const refusedCount = valid.filter((r) => nodeErrors(r.line).length).length;

  const reset = () => {
    setFile(null);
    setError(null);
    run.reset();
  };
  const load = async (f: File) => {
    if (!/\.csv$/i.test(f.name) && f.type !== "text/csv") return setError(`${f.name} is not a CSV file.`);
    if (f.size > 2_000_000) return setError("The file is larger than 2 MB. Split it and import in parts.");
    const table = parseCsv(await f.text());
    if (table.length < 2) return setError("The file has no rows under its header.");
    setError(null);
    setFile({ name: f.name, table });
  };

  const submit = (close: () => void) => {
    const wards = wardsOf(dept);
    const rows: NewPatient[] = valid.map(({ data: d }) => ({
      firstName: d.firstName ?? "",
      lastName: d.lastName ?? "",
      sex: (d.sex?.toUpperCase() === "M" ? "M" : "F") as "F" | "M",
      dob: toIsoDate(d.dob ?? "") ?? "",
      bloodType: d.bloodType?.replace("−", "-").toUpperCase() ?? "Unknown",
      ward: d.ward && wards.includes(d.ward) ? d.ward : (wards[0] ?? ""),
      bed: d.bed ?? null,
      attendingId: me?.id ?? "",
      reason: d.reason ?? "Imported admission",
      allergies: d.allergies ? d.allergies.split(/[;|]/).map((a) => a.trim()).filter(Boolean) : [],
      cnas: d.cnas ?? "",
      departmentId: dept,
      custom: { cnas: d.cnas ?? null },
    }));
    run.mutate(rows, {
      onSuccess: () => {
        close();
        reset();
      },
    });
  };

  return (
    <Dialog
      isOpen={isOpen}
      onOpenChange={(o) => {
        if (!o) reset();
        onOpenChange(o);
      }}
      size="lg"
      title="Import patients"
      description={`Admit several patients to ${deptName(dept)} from a CSV file. Nothing is saved until you confirm.`}
      footer={(close) =>
        run.isPending ? null : parsed ? (
          <>
            <Button variant="ghost" onPress={reset}>Choose another file</Button>
            <Button variant="primary" isDisabled={!valid.length} onPress={() => submit(close)}>Import {valid.length} patient{valid.length === 1 ? "" : "s"}</Button>
          </>
        ) : (
          <Button variant="ghost" onPress={close}>Cancel</Button>
        )
      }
    >
      {run.isPending ? (
        <div className="flex flex-col items-center gap-4 py-12" role="status">
          <MarkSpinner size={40} label="Importing" />
          <p className="text-body text-muted-foreground">Admitting {valid.length} patients on this node…</p>
        </div>
      ) : !parsed ? (
        <div className="flex flex-col gap-4">
          <DropZone
            aria-label="CSV file"
            onDrop={async (e) => {
              const item = e.items.find((i) => i.kind === "file");
              if (item && item.kind === "file") load(await item.getFile());
            }}
            className={({ isDropTarget }) => cx("flex flex-col items-center gap-3 rounded-[20px] border border-dashed px-6 py-10 text-center outline-none transition-colors data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring", isDropTarget ? "border-primary bg-muted" : "border-input")}
          >
            <span className="flex size-12 items-center justify-center rounded-full bg-subtle"><FileCsvIcon size={24} /></span>
            <div className="flex flex-col gap-1">
              <span className="text-body-strong">Drop a CSV file here</span>
              <span className="text-meta text-faint-foreground">Columns are matched by name, in English or French. Up to 2 MB.</span>
            </div>
            <FileTrigger acceptedFileTypes={[".csv", "text/csv"]} onSelect={(fl) => fl?.[0] && load(fl[0])}>
              <Button>Choose file</Button>
            </FileTrigger>
          </DropZone>
          {error && <p role="alert" className="flex items-center gap-2 text-body text-alert"><WarningCircleIcon size={16} />{error}</p>}
          <div className="flex items-center justify-between rounded-panel bg-muted px-4 py-3">
            <span className="text-meta text-muted-foreground">No file at hand? Use a sample with one row that needs fixing.</span>
            <div className="flex gap-1">
              <AriaButton onPress={() => downloadCsv("saga-patients-template.csv", SAMPLE)} className="flex items-center gap-1.5 rounded-control px-2.5 py-1.5 text-chip outline-none data-[hovered]:bg-subtle data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring"><DownloadSimpleIcon size={14} />Template</AriaButton>
              <Button size="sm" onPress={() => setFile({ name: "sample-admissions.csv", table: SAMPLE })}>Use sample</Button>
            </div>
          </div>
        </div>
      ) : (
        <div className="flex flex-col gap-3">
          <div className="flex items-center gap-3 text-body">
            <FileCsvIcon size={20} />
            <span className="font-medium">{file?.name}</span>
            <span className="text-meta text-faint-foreground">{parsed.rows.length} rows · {parsed.mapped.length} columns recognised</span>
          </div>
          <div className="max-h-[340px] overflow-auto rounded-panel border border-border">
            <table className="w-full text-left text-body">
              <thead className="sticky top-0 bg-muted text-meta text-faint-foreground">
                <tr>{["", "Line", "Name", "Sex", "Born", "Blood", "Ward", "Reason"].map((h) => <th key={h} className="whitespace-nowrap px-3 py-2 font-medium">{h}</th>)}</tr>
              </thead>
              <tbody className="divide-y divide-separator">
                {parsed.rows.map((r) => ({ ...r, errors: [...r.errors, ...nodeErrors(r.line)] })).map((r) => (
                  <tr key={r.line} className={r.errors.length ? "bg-alert-soft/40" : undefined}>
                    <td className="px-3 py-2">{r.errors.length ? <WarningCircleIcon size={16} className="text-alert" aria-label="Has errors" /> : <CheckCircleIcon size={16} weight="fill" className="text-foreground" aria-label="Ready" />}</td>
                    <td className="px-3 py-2 text-mono text-faint-foreground">{r.line}</td>
                    <td className="whitespace-nowrap px-3 py-2">
                      {[r.data.firstName, r.data.lastName].filter(Boolean).join(" ") || "—"}
                      {!!r.errors.length && <span className="block text-meta text-alert">{r.errors.join(", ")}</span>}
                    </td>
                    <td className="px-3 py-2">{r.data.sex ?? "—"}</td>
                    <td className="whitespace-nowrap px-3 py-2 text-mono">{r.data.dob ?? "—"}</td>
                    <td className="px-3 py-2">{r.data.bloodType ?? "—"}</td>
                    <td className="whitespace-nowrap px-3 py-2">{r.data.ward ?? wardsOf(dept)[0] ?? "—"}</td>
                    <td className="px-3 py-2 text-muted-foreground">{r.data.reason ?? "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {refusedCount > 0 && (
            <p role="alert" className="flex items-center gap-2 text-body text-alert">
              <WarningCircleIcon size={16} className="shrink-0" />
              Nothing was imported: the node refused {refusedCount} row{refusedCount === 1 ? "" : "s"}. Fix {refusedCount === 1 ? "it" : "them"} in the file and import it again.
            </p>
          )}
          <p className="text-meta text-faint-foreground">
            {valid.length} ready · {parsed.rows.length - valid.length} skipped. Rows with errors are not imported; fix them in the file and import again.
          </p>
        </div>
      )}
    </Dialog>
  );
}
