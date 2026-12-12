import { useEffect, useRef, useState, type ReactNode } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Button as AriaButton, MenuTrigger } from "react-aria-components";
import { toast } from "sonner";
import { ArrowsLeftRightIcon, ArrowSquareOutIcon, CopyIcon, DotsThreeIcon, ShareNetworkIcon, SignOutIcon } from "@phosphor-icons/react";
import { StatusDot } from "@/components/ui/badges";
import { Checkbox, Select, TextField } from "@/components/ui/fields";
import { Button } from "@/components/ui/button";
import { Dialog, Menu, MenuItem, MenuSeparator, Popover } from "@/components/ui/overlays";
import { useT } from "@/i18n";
import { useDepartmentNames } from "@/shared/stores/departments-store";
import { Spinner } from "@/components/ui/feedback";
import { IconButton } from "@/components/ui/button";
import { cx } from "@/lib/cx";
import { fullName } from "@/shared/lib/patient";
import { useStaff } from "../api/queries";
import { useUpdatePatient } from "../api/mutations";
import { STATUS, STATUS_ORDER } from "../lib/patients";
import type { Column, PatientStatus, PatientSummary } from "../types";

export function EditableCell({ patient, field, column, display, value }: { patient: PatientSummary; field: "ward" | "custom"; column?: Column; display: ReactNode; value: string }) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(value);
  const update = useUpdatePatient();
  const { data: staff } = useStaff();
  const input = useRef<HTMLInputElement | HTMLSelectElement>(null);

  useEffect(() => {
    if (editing) {
      setDraft(value);
      requestAnimationFrame(() => input.current?.focus());
    }
  }, [editing, value]);

  if (column?.type === "checkbox") {
    return (
      <Checkbox
        aria-label={column.label}
        isSelected={!!patient.custom[column.id]}
        onChange={(on) => update.mutate({ patient, patch: { custom: { [column.id]: on } } })}
      />
    );
  }

  const save = () => {
    setEditing(false);
    if (draft === value) return;
    if (field === "ward") {
      const [ward, bed] = draft.split("·").map((s) => s.trim());
      update.mutate({ patient, patch: { ward: ward || patient.ward, bed: bed || null } }, { onSuccess: () => toast.success("Ward updated", { description: `${fullName(patient)} → ${draft} · saved on this node` }) });
    } else if (column) {
      const v = column.type === "number" ? (draft === "" ? null : column.id === "cnas" ? draft : Number(draft)) : draft || null;
      update.mutate({ patient, patch: column.id === "cnas" ? { cnas: draft } : { custom: { [column.id]: v } } });
    }
  };
  const onKey = (e: React.KeyboardEvent) => {
    if (e.key === "Enter") save();
    if (e.key === "Escape") setEditing(false);
  };

  if (editing) {
    const cls = "h-9 w-full -mx-1 rounded-control bg-card px-2 text-body outline-none ring-2 ring-foreground";
    if (column?.type === "select" || column?.type === "person") {
      const opts = column.type === "person" ? (staff ?? []).map((s) => ({ v: s.id, l: s.name })) : (column.options ?? []).map((o) => ({ v: o, l: o }));
      return (
        <select ref={input as React.RefObject<HTMLSelectElement>} value={draft} onChange={(e) => setDraft(e.target.value)} onBlur={save} onKeyDown={onKey} className={cls}>
          <option value="">—</option>
          {opts.map((o) => <option key={o.v} value={o.v}>{o.l}</option>)}
        </select>
      );
    }
    return (
      <input
        ref={input as React.RefObject<HTMLInputElement>}
        type={column?.type === "date" ? "date" : column?.type === "number" && column.id !== "cnas" ? "number" : "text"}
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={save}
        onKeyDown={onKey}
        aria-label={column?.label ?? "Ward · Bed"}
        className={cx(cls, column?.id === "cnas" && "font-mono")}
      />
    );
  }

  return (
    <div
      role="button"
      tabIndex={0}
      title="Click to edit"
      onClick={() => setEditing(true)}
      onKeyDown={(e) => e.key === "Enter" && setEditing(true)}
      className="-mx-1.5 flex h-9 cursor-text items-center gap-2 truncate rounded-control px-1.5 outline-none ring-input transition-shadow hover:ring-1 focus-visible:ring-2 focus-visible:ring-foreground"
    >
      <span className="truncate">{display}</span>
      {update.isPending && <Spinner size={12} />}
    </div>
  );
}

export function StatusCell({ patient }: { patient: PatientSummary }) {
  const update = useUpdatePatient();
  const s = STATUS[patient.status];
  return (
    <MenuTrigger>
      <AriaButton aria-label={`Status: ${s.label}. Change`} className="-mx-1.5 flex h-8 items-center rounded-control px-1.5 outline-none data-[hovered]:bg-subtle data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring">
        <StatusDot tone={s.tone}>{s.label}</StatusDot>
      </AriaButton>
      <Popover placement="bottom start" className="w-48">
        <Menu
          aria-label="Set status"
          onAction={(k) => update.mutate({ patient, patch: { status: k as PatientStatus } }, { onSuccess: () => toast.success(`${fullName(patient)} · ${STATUS[k as PatientStatus].label}`) })}
        >
          {STATUS_ORDER.map((st) => (
            <MenuItem key={st} id={st} textValue={STATUS[st].label}>
              <StatusDot tone={STATUS[st].tone}>{STATUS[st].label}</StatusDot>
            </MenuItem>
          ))}
        </Menu>
      </Popover>
    </MenuTrigger>
  );
}

export function RowActions({ patient }: { patient: PatientSummary }) {
  const navigate = useNavigate();
  const update = useUpdatePatient();
  const [moving, setMoving] = useState(false);
  return (
    <>
      <MenuTrigger>
        <IconButton icon={DotsThreeIcon} aria-label={`Actions for ${fullName(patient)}`} size="sm" iconClassName="text-faint-foreground" />
        <Popover placement="bottom end" className="w-60">
          <Menu
            aria-label="Patient actions"
            onAction={(k) => {
              if (k === "open") navigate({ to: "/patients/$id", params: { id: patient.id } });
              if (k === "share") navigate({ to: "/patients/$id", params: { id: patient.id }, search: { share: 1 } });
              if (k === "copy") {
                navigator.clipboard?.writeText(patient.mrn);
                toast("MRN copied", { description: patient.mrn });
              }
              if (k === "move") setMoving(true);
              if (k === "discharge") update.mutate({ patient, patch: { status: "discharged", ward: "Discharged", bed: null } }, { onSuccess: () => toast.success(`${fullName(patient)} discharged`, { description: "The bed is free again in Resources." }) });
            }}
          >
            <MenuItem id="open" icon={ArrowSquareOutIcon}>Open medical record</MenuItem>
            <MenuItem id="share" icon={ShareNetworkIcon}>Share with a hospital…</MenuItem>
            <MenuItem id="copy" icon={CopyIcon} shortcut="MRN">Copy MRN</MenuItem>
            <MenuSeparator />
            <MenuItem id="move" icon={ArrowsLeftRightIcon} isDisabled={patient.status === "discharged"}>Move to department…</MenuItem>
            <MenuItem id="discharge" icon={SignOutIcon} isDisabled={patient.status === "discharged"}>Discharge</MenuItem>
          </Menu>
        </Popover>
      </MenuTrigger>
      {moving && <MoveDialog patient={patient} onClose={() => setMoving(false)} />}
    </>
  );
}

/** Moves a patient to another open department of this hospital, e.g. out of a closed one. */
function MoveDialog({ patient, onClose }: { patient: PatientSummary; onClose: () => void }) {
  const t = useT();
  const update = useUpdatePatient();
  const { names, closed } = useDepartmentNames();
  const options = Object.entries(names)
    .filter(([id]) => id !== patient.departmentId && closed[id] === undefined)
    .map(([id, label]) => ({ id, label }));
  const [dept, setDept] = useState(options[0]?.id ?? "");
  const [ward, setWard] = useState("");
  const move = () =>
    update.mutate(
      { patient, patch: { departmentId: dept, ward: ward.trim() } },
      { onSuccess: () => { toast.success(t("patients.move.done", { name: fullName(patient), dept: names[dept] ?? dept })); onClose(); } },
    );
  return (
    <Dialog isOpen onOpenChange={(o) => !o && onClose()} size="sm" title={t("patients.move.title", { name: fullName(patient) })} description={t("patients.move.hint")} footer={(close) => (
      <>
        <Button variant="ghost" onPress={close}>Cancel</Button>
        <Button variant="primary" isDisabled={!dept || !ward.trim() || update.isPending} onPress={move}>{t("patients.move.action")}</Button>
      </>
    )}>
      <div className="flex flex-col gap-4">
        {options.length === 0 ? (
          <p className="text-body text-muted-foreground">{t("patients.move.none")}</p>
        ) : (
          <>
            <Select label={t("patients.move.department")} selectedKey={dept} onSelectionChange={(k) => setDept(String(k))} options={options} />
            <TextField label={t("patients.move.ward")} value={ward} onChange={setWard} autoFocus />
          </>
        )}
      </div>
    </Dialog>
  );
}
