import { Link } from "@tanstack/react-router";
import { CaretUpDownIcon, CaretUpIcon, CaretDownIcon, HashIcon, TextTIcon, CalendarBlankIcon, ListBulletsIcon, UserIcon, PaperclipIcon, CheckSquareIcon, UsersIcon, WarningCircleIcon, type Icon } from "@phosphor-icons/react";
import { Avatar } from "@/components/ui/avatar";
import { StatusDot } from "@/components/ui/badges";
import { Checkbox } from "@/components/ui/fields";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { STATUS } from "@/lib/patients";
import { ageOf, fullName, type PatientQuery } from "@/api/patients";
import { ago } from "@/lib/format";
import { cx } from "@/lib/cx";
import type { Column, ColumnType, Patient, Staff } from "@/mocks/types";
import { EditableCell, RowActions, StatusCell } from "./cells";
import { AddColumnButton } from "./add-column";

export const TYPE_ICON: Record<ColumnType, Icon> = { text: TextTIcon, number: HashIcon, date: CalendarBlankIcon, select: ListBulletsIcon, person: UserIcon, file: PaperclipIcon, checkbox: CheckSquareIcon };

const WIDTH: Record<string, number> = { mrn: 116, patient: 280, ageSex: 92, blood: 72, ward: 150, attending: 180, status: 136, allergies: 170 };
const SORTABLE: Record<string, PatientQuery["sort"]> = { mrn: "mrn", patient: "name", ageSex: "age", ward: "ward", attending: "attending", status: "status" };

export interface TableProps {
  rows: Patient[] | undefined;
  columns: Column[];
  staff: Staff[];
  isLoading: boolean;
  isError: boolean;
  onRetry: () => void;
  selected: Set<string>;
  onSelect: (ids: Set<string>) => void;
  sort?: PatientQuery["sort"];
  dir?: "asc" | "desc";
  onSort: (s: PatientQuery["sort"]) => void;
  pageSize: number;
}

/** Board UI data-grid on SAGA tokens: Snow header, 56 px rows, inline-editable cells. */
export function PatientsTable({ rows, columns, staff, isLoading, isError, onRetry, selected, onSelect, sort, dir, onSort, pageSize }: TableProps) {
  const PLACEHOLDER: Column[] = ["mrn", "patient", "ageSex", "blood", "ward", "attending", "status", "allergies"].map((id) => ({ id, label: "", type: "text", builtIn: true, visible: true }));
  const visible = columns.length ? columns.filter((c) => c.visible) : PLACEHOLDER;
  const allOnPage = rows?.length ? rows.every((r) => selected.has(r.id)) : false;
  const someOnPage = rows?.some((r) => selected.has(r.id)) ?? false;
  const doctor = (id: string) => staff.find((s) => s.id === id)?.name ?? "—";

  if (isError) return <ErrorState onRetry={onRetry} />;

  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[1180px] border-separate border-spacing-0 text-left">
        <thead>
          <tr className="h-10 bg-muted">
            <th className="w-10 border-b border-border pl-4">
              <Checkbox
                aria-label="Select all on this page"
                isSelected={allOnPage}
                isIndeterminate={!allOnPage && someOnPage}
                onChange={(on) => {
                  const next = new Set(selected);
                  for (const r of rows ?? []) on ? next.add(r.id) : next.delete(r.id);
                  onSelect(next);
                }}
              />
            </th>
            {visible.map((c) => {
              const s = SORTABLE[c.id];
              const TI = TYPE_ICON[c.type];
              return (
                <th key={c.id} scope="col" style={{ width: WIDTH[c.id] ?? 170 }} className="whitespace-nowrap border-b border-border px-3 text-body-strong font-medium text-muted-foreground">
                  {s ? (
                    <button type="button" onClick={() => onSort(s)} className="inline-flex items-center gap-1 rounded-[4px] outline-none hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring">
                      {c.label}
                      {sort === s ? dir === "asc" ? <CaretUpIcon size={12} weight="bold" /> : <CaretDownIcon size={12} weight="bold" /> : <CaretUpDownIcon size={12} className="text-faint-foreground" />}
                    </button>
                  ) : (
                    <span className="inline-flex items-center gap-1.5">
                      {!c.builtIn && <TI size={13} className="text-faint-foreground" aria-label={`${c.type} field`} />}
                      {c.label}
                    </span>
                  )}
                </th>
              );
            })}
            <th className="w-12 border-b border-border pr-3 text-right">
              <AddColumnButton />
            </th>
          </tr>
        </thead>
        <tbody>
          {isLoading &&
            Array.from({ length: pageSize }, (_, i) => (
              <tr key={i} className="h-14">
                <td className="border-b border-separator pl-4"><Skeleton className="size-4" /></td>
                {visible.map((c) => (
                  <td key={c.id} className="border-b border-separator px-3">
                    {c.id === "patient" ? (
                      <span className="flex items-center gap-2.5"><Skeleton className="size-6 rounded-full" /><span className="flex flex-col gap-1.5"><Skeleton className="h-3 w-28" /><Skeleton className="h-2.5 w-36" /></span></span>
                    ) : (
                      <Skeleton className={cx("h-3", i % 2 ? "w-2/3" : "w-1/2")} />
                    )}
                  </td>
                ))}
                <td className="border-b border-separator" />
              </tr>
            ))}
          {!isLoading && rows?.length === 0 && (
            <tr>
              <td colSpan={visible.length + 2}>
                <EmptyState icon={UsersIcon} title="No patients match" description="Change the search or the filters. New admissions on this node appear here instantly." />
              </td>
            </tr>
          )}
          {!isLoading &&
            rows?.map((p) => {
              const sel = selected.has(p.id);
              return (
                <tr key={p.id} className={cx("group h-14 transition-colors", sel ? "bg-subtle" : "hover:bg-muted")}>
                  <td className="border-b border-separator pl-4">
                    <Checkbox
                      aria-label={`Select ${fullName(p)}`}
                      isSelected={sel}
                      onChange={(on) => {
                        const next = new Set(selected);
                        on ? next.add(p.id) : next.delete(p.id);
                        onSelect(next);
                      }}
                    />
                  </td>
                  {visible.map((c) => (
                    <td key={c.id} className="whitespace-nowrap border-b border-separator px-3 text-body">
                      {renderCell(c, p, doctor(p.attendingId), staff)}
                    </td>
                  ))}
                  <td className="border-b border-separator pr-3 text-right">
                    <RowActions patient={p} />
                  </td>
                </tr>
              );
            })}
        </tbody>
      </table>
    </div>
  );
}

function renderCell(c: Column, p: Patient, doctor: string, staff: Staff[]) {
  switch (c.id) {
    case "mrn":
      return <span className="text-mono text-muted-foreground">{p.mrn}</span>;
    case "patient":
      return (
        <Link to="/patients/$id" params={{ id: p.id }} className="flex items-center gap-2.5 rounded-control outline-none focus-visible:outline-2 focus-visible:outline-ring">
          <Avatar name={fullName(p)} size="sm" />
          <span className="flex min-w-0 flex-col">
            <span className="truncate text-body-strong group-hover:underline group-hover:decoration-input group-hover:underline-offset-4">{fullName(p)}</span>
            <span className="truncate text-meta text-faint-foreground">{p.status === "outpatient" ? "Consultation" : "Admitted"} {ago(p.admittedAt)} · {p.reason}</span>
          </span>
        </Link>
      );
    case "ageSex":
      return `${ageOf(p.dob)} · ${p.sex}`;
    case "blood":
      return <span className="text-body-strong">{p.bloodType}</span>;
    case "ward":
      return <EditableCell patient={p} field="ward" display={p.bed ? `${p.ward} · ${p.bed}` : p.ward} value={p.bed ? `${p.ward} · ${p.bed}` : p.ward} />;
    case "attending":
      return <span className="truncate">{doctor}</span>;
    case "status":
      return <StatusCell patient={p} />;
    case "allergies":
      return p.allergies.length ? (
        <span className="inline-flex items-center gap-1.5 text-alert">
          <WarningCircleIcon size={14} weight="bold" aria-hidden />
          {p.allergies.join(", ")}
        </span>
      ) : (
        <span className="text-faint-foreground">None</span>
      );
    default:
      return <EditableCell patient={p} field="custom" column={c} display={formatCustom(c, p.custom[c.id], staff)} value={p.custom[c.id] == null ? "" : String(p.custom[c.id])} />;
  }
}

export function formatCustom(c: Column, v: unknown, staff: Staff[]) {
  if (v === null || v === undefined || v === "") return <span className="text-faint-foreground">—</span>;
  if (c.type === "checkbox") return v ? "Yes" : "No";
  if (c.type === "person") return staff.find((s) => s.id === v)?.name ?? String(v);
  if (c.type === "number" || c.id === "cnas") return <span className="text-mono text-muted-foreground">{String(v)}</span>;
  if (c.type === "date") return new Date(String(v)).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
  return String(v);
}

export { StatusDot, STATUS };
