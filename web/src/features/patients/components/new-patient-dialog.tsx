import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Form } from "react-aria-components";
import { WarningCircleIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/overlays";
import { Select, TextField, fieldClass } from "@/components/ui/fields";
import { SegmentedControl } from "@/components/ui/tabs";
import { useDepartment } from "@/stores/ui";
import { deptName } from "@/lib/departments";
import { isApiError } from "@/shared/api/errors";
import { useAttendings, useColumns } from "../api/queries";
import { useCreatePatient } from "../api/mutations";
import { BLOOD_TYPES, wardsOf } from "../lib/patients";
import type { Column } from "../types";

// Fields this form has an input for; any other 422 field is listed under the form.
const SHOWN = ["firstName", "lastName", "dob", "bed", "reason", "allergies", "cnas", "custom.cnas"];

const customValue = (c: Column, raw: string) => (raw === "" ? null : c.type === "number" && c.id !== "cnas" ? Number(raw) : raw);

/** Admission form. The record is created on this node and synced to the network afterwards. */
export function NewPatientDialog({ isOpen, onOpenChange }: { isOpen: boolean; onOpenChange: (o: boolean) => void }) {
  const { dept } = useDepartment();
  const { data: doctors = [] } = useAttendings();
  const { data: columns = [] } = useColumns(dept);
  const create = useCreatePatient();
  const navigate = useNavigate();
  const wards = wardsOf(dept);
  const [sex, setSex] = useState<"F" | "M">("F");
  const [blood, setBlood] = useState("O+");
  const [pickedWard, setWard] = useState("");
  const [pickedAttending, setAttending] = useState("");
  const ward = pickedWard || wards[0] || "";
  // Default to a doctor of this department (the API lists staff by name, all departments).
  const attending = pickedAttending || (doctors.find((d) => d.departmentId === dept) ?? doctors[0])?.id || "";
  const cnasRequired = columns.find((c) => c.id === "cnas")?.required;
  // Required custom columns get an input; the node answers 422 `custom.<key>` when one is empty.
  const requiredCustom = columns.filter((c) => !c.builtIn && c.required && c.id !== "cnas" && c.type !== "checkbox" && c.type !== "file");
  const fields = isApiError(create.error, 422) ? (create.error.fields ?? {}) : {};
  const err = (k: string) => ({ isInvalid: !!fields[k], errorMessage: fields[k] });
  const other = Object.entries(fields).filter(([k]) => !SHOWN.includes(k) && !requiredCustom.some((c) => k === `custom.${c.id}`) && k !== "attendingId" && k !== "ward");

  return (
    <Dialog
      isOpen={isOpen}
      onOpenChange={(o) => {
        if (!o) create.reset();
        onOpenChange(o);
      }}
      size="lg"
      title="New patient"
      description={`Admit to ${deptName(dept)} · saved on this node, then synced to the network`}
    >
      {(close) => (
        <Form
          className="flex flex-col gap-4 pb-2"
          onSubmit={(e) => {
            e.preventDefault();
            const f = new FormData(e.currentTarget);
            const s = (k: string) => String(f.get(k) ?? "").trim();
            const cnas = s("cnas");
            create.mutate(
              {
                firstName: s("firstName"),
                lastName: s("lastName"),
                sex,
                dob: s("dob"),
                bloodType: blood,
                ward,
                bed: s("bed") || null,
                attendingId: attending,
                reason: s("reason"),
                allergies: s("allergies").split(",").map((a) => a.trim()).filter(Boolean),
                cnas,
                departmentId: dept,
                custom: { cnas: cnas || null, ...Object.fromEntries(requiredCustom.map((c) => [c.id, customValue(c, s(`custom.${c.id}`))])) },
              },
              {
                onSuccess: (p) => {
                  close();
                  navigate({ to: "/patients/$id", params: { id: p.id } });
                },
              },
            );
          }}
        >
          <div className="grid grid-cols-2 gap-3">
            <TextField name="firstName" label="First name" isRequired autoFocus {...err("firstName")} />
            <TextField name="lastName" label="Last name" isRequired {...err("lastName")} />
          </div>
          <div className="grid grid-cols-[1fr_1fr_1fr] items-end gap-3">
            <div className="flex flex-col gap-1.5">
              <span className="text-body-strong">Sex</span>
              <SegmentedControl aria-label="Sex" value={sex} onChange={(v) => setSex(v as "F" | "M")} items={[{ id: "F", label: "Female" }, { id: "M", label: "Male" }]} className="w-full" />
            </div>
            <label className="flex flex-col gap-1.5">
              <span className="text-body-strong">Date of birth</span>
              <input name="dob" type="date" required aria-invalid={!!fields.dob || undefined} max={new Date().toISOString().slice(0, 10)} className={fieldClass} />
              {fields.dob ? <span className="text-meta text-alert">{fields.dob}</span> : null}
            </label>
            <Select label="Blood type" selectedKey={blood} onSelectionChange={(k) => setBlood(String(k))} options={BLOOD_TYPES.map((b) => ({ id: b, label: b }))} />
          </div>
          <div className="grid grid-cols-[1fr_120px_1fr] gap-3">
            <Select label="Ward" selectedKey={ward} onSelectionChange={(k) => setWard(String(k))} options={wards.map((w) => ({ id: w, label: w }))} />
            <TextField name="bed" label="Bed" placeholder="12B" {...err("bed")} />
            <Select label="Attending" selectedKey={attending} onSelectionChange={(k) => setAttending(String(k))} options={doctors.map((d) => ({ id: d.id, label: d.name }))} />
          </div>
          <TextField name="reason" label="Reason for admission" placeholder="Chest pain at rest for 3 hours" isRequired {...err("reason")} />
          <div className="grid grid-cols-2 gap-3">
            <TextField name="allergies" label="Allergies" placeholder="Penicillin, latex" description="Separate with commas. Shown in red on every screen." {...err("allergies")} />
            <TextField
              name="cnas"
              label="CNAS no."
              placeholder="16 8204 1132 47"
              inputClassName="font-mono"
              isRequired={cnasRequired}
              isInvalid={!!(fields.cnas ?? fields["custom.cnas"])}
              errorMessage={fields.cnas ?? fields["custom.cnas"]}
            />
          </div>
          {requiredCustom.length > 0 && (
            <div className="grid grid-cols-2 gap-3">
              {requiredCustom.map((c) => (
                <TextField key={c.id} name={`custom.${c.id}`} label={c.label} isRequired type={c.type === "date" ? "date" : c.type === "number" && !c.format ? "number" : "text"} placeholder={c.format} {...err(`custom.${c.id}`)} />
              ))}
            </div>
          )}
          {(fields.ward || fields.attendingId || other.length > 0) && (
            <ul role="alert" className="flex flex-col gap-1 text-meta text-alert">
              {fields.ward ? <li>Ward: {fields.ward}</li> : null}
              {fields.attendingId ? <li>Attending: {fields.attendingId}</li> : null}
              {other.map(([k, m]) => <li key={k}>{k.replace(/^custom\./, "")}: {m}</li>)}
            </ul>
          )}
          <p className="flex items-center gap-2 rounded-panel bg-muted px-3 py-2.5 text-meta text-muted-foreground">
            <WarningCircleIcon size={16} className="shrink-0" />
            Check the identity against the national ID card. Duplicates across hospitals are merged by CNAS number.
          </p>
          <div className="-mx-6 mt-1 flex justify-end gap-2 border-t border-separator px-6 pt-4">
            <Button variant="ghost" onPress={close}>Cancel</Button>
            <Button variant="primary" type="submit" isDisabled={create.isPending || !attending}>{create.isPending ? "Admitting…" : "Admit patient"}</Button>
          </div>
        </Form>
      )}
    </Dialog>
  );
}
