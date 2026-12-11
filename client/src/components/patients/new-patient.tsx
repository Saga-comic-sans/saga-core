import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Form } from "react-aria-components";
import { WarningCircleIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/overlays";
import { Select, TextField, fieldClass } from "@/components/ui/fields";
import { SegmentedControl } from "@/components/ui/tabs";
import { useColumns, useCreatePatient, useStaff } from "@/hooks/queries";
import { useDepartment } from "@/stores/ui";
import { deptName } from "@/lib/departments";
import { BLOOD_TYPES } from "@/lib/patients";

export const WARDS: Record<string, string[]> = {
  cardiology: ["Cardio A", "Cardio B", "ICU", "Step-down"],
  emergency: ["ER bay", "Observation", "Resus"],
  icu: ["ICU"],
  pediatrics: ["Peds A", "Peds B"],
  maternity: ["Labour", "Post-natal"],
  surgery: ["Surgery A", "Surgery B", "Recovery"],
  oncology: ["Onco day unit", "Onco ward"],
};

/** Admission form. The record is created on this node and synced to the network afterwards. */
export function NewPatientDialog({ isOpen, onOpenChange }: { isOpen: boolean; onOpenChange: (o: boolean) => void }) {
  const { dept } = useDepartment();
  const { data: staff = [] } = useStaff();
  const { data: columns = [] } = useColumns(dept);
  const create = useCreatePatient();
  const navigate = useNavigate();
  const doctors = staff.filter((s) => s.role === "Attending physician" || s.role === "Resident");
  const [sex, setSex] = useState<"F" | "M">("F");
  const [blood, setBlood] = useState("O+");
  const [ward, setWard] = useState(WARDS[dept][0]);
  const [attending, setAttending] = useState(doctors[0]?.id ?? "s-haddad");
  const cnasRequired = columns.find((c) => c.id === "cnas")?.required;

  return (
    <Dialog
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      size="lg"
      title="New patient"
      description={`Admit to ${deptName(dept)} · saved on node-03, then synced to the network`}
    >
      {(close) => (
        <Form
          className="flex flex-col gap-4 pb-2"
          onSubmit={(e) => {
            e.preventDefault();
            const f = new FormData(e.currentTarget);
            const s = (k: string) => String(f.get(k) ?? "").trim();
            create.mutate(
              {
                firstName: s("firstName"),
                lastName: s("lastName"),
                sex,
                dob: s("dob"),
                bloodType: blood,
                ward,
                bed: s("bed"),
                attendingId: attending,
                reason: s("reason"),
                allergies: s("allergies").split(",").map((a) => a.trim()).filter(Boolean),
                cnas: s("cnas"),
                departmentId: dept,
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
            <TextField name="firstName" label="First name" isRequired autoFocus />
            <TextField name="lastName" label="Last name" isRequired />
          </div>
          <div className="grid grid-cols-[1fr_1fr_1fr] items-end gap-3">
            <div className="flex flex-col gap-1.5">
              <span className="text-body-strong">Sex</span>
              <SegmentedControl aria-label="Sex" value={sex} onChange={(v) => setSex(v as "F" | "M")} items={[{ id: "F", label: "Female" }, { id: "M", label: "Male" }]} className="w-full" />
            </div>
            <label className="flex flex-col gap-1.5">
              <span className="text-body-strong">Date of birth</span>
              <input name="dob" type="date" required max={new Date().toISOString().slice(0, 10)} className={fieldClass} />
            </label>
            <Select label="Blood type" selectedKey={blood} onSelectionChange={(k) => setBlood(String(k))} options={BLOOD_TYPES.map((b) => ({ id: b, label: b }))} />
          </div>
          <div className="grid grid-cols-[1fr_120px_1fr] gap-3">
            <Select label="Ward" selectedKey={ward} onSelectionChange={(k) => setWard(String(k))} options={WARDS[dept].map((w) => ({ id: w, label: w }))} />
            <TextField name="bed" label="Bed" placeholder="12B" />
            <Select label="Attending" selectedKey={attending} onSelectionChange={(k) => setAttending(String(k))} options={doctors.map((d) => ({ id: d.id, label: d.name }))} />
          </div>
          <TextField name="reason" label="Reason for admission" placeholder="Chest pain at rest for 3 hours" isRequired />
          <div className="grid grid-cols-2 gap-3">
            <TextField name="allergies" label="Allergies" placeholder="Penicillin, latex" description="Separate with commas. Shown in red on every screen." />
            <TextField name="cnas" label="CNAS no." placeholder="16 8204 1132 47" inputClassName="font-mono" isRequired={cnasRequired} />
          </div>
          <p className="flex items-center gap-2 rounded-panel bg-muted px-3 py-2.5 text-meta text-muted-foreground">
            <WarningCircleIcon size={16} className="shrink-0" />
            Check the identity against the national ID card. Duplicates across hospitals are merged by CNAS number.
          </p>
          <div className="-mx-6 mt-1 flex justify-end gap-2 border-t border-separator px-6 pt-4">
            <Button variant="ghost" onPress={close}>Cancel</Button>
            <Button variant="primary" type="submit" isDisabled={create.isPending}>{create.isPending ? "Admitting…" : "Admit patient"}</Button>
          </div>
        </Form>
      )}
    </Dialog>
  );
}
