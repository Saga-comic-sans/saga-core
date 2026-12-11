import { useState } from "react";
import { Dialog, DialogTrigger, Heading } from "react-aria-components";
import { ColumnsPlusRightIcon, XIcon } from "@phosphor-icons/react";
import { Button, IconButton } from "@/components/ui/button";
import { Switch, TextField, FieldRow } from "@/components/ui/fields";
import { Popover, Tooltip } from "@/components/ui/overlays";
import { useDepartment } from "@/stores/ui";
import { TYPE_ICON } from "@/shared/lib/field-type-icon";
import { deptName } from "@/lib/departments";
import { cx } from "@/lib/cx";
import { isApiError } from "@/shared/api/errors";
import { useAddColumn } from "../api/mutations";
import type { ColumnType } from "../types";

const TYPES: { id: ColumnType; label: string }[] = [
  { id: "text", label: "Text" },
  { id: "number", label: "Number" },
  { id: "date", label: "Date" },
  { id: "select", label: "Select" },
  { id: "person", label: "Person" },
  { id: "checkbox", label: "Checkbox" },
];

/** "Add column" popover (Figma: Patients · Add column). Extends the department's patient schema. */
export function AddColumnButton() {
  const { dept } = useDepartment();
  const add = useAddColumn(dept);
  const fields = isApiError(add.error, 422) ? (add.error.fields ?? {}) : {};
  const [label, setLabel] = useState("");
  const [type, setType] = useState<ColumnType>("text");
  const [format, setFormat] = useState("");
  const [options, setOptions] = useState("");
  const [required, setRequired] = useState(false);
  const [shared, setShared] = useState(true);
  const reset = () => {
    setLabel("");
    setType("text");
    setFormat("");
    setOptions("");
    setRequired(false);
    setShared(true);
    add.reset();
  };

  return (
    <DialogTrigger onOpenChange={(o) => !o && reset()}>
      <Tooltip content="Add a column to the patient schema">
        <IconButton icon={ColumnsPlusRightIcon} aria-label="Add column" variant="outline" size="sm" />
      </Tooltip>
      <Popover placement="bottom end" className="w-[360px]">
        <Dialog className="outline-none">
          {({ close }) => (
            <form
              className="flex flex-col gap-4 p-4"
              onSubmit={(e) => {
                e.preventDefault();
                if (!label.trim()) return;
                add.mutate(
                  {
                    label: label.trim(),
                    type,
                    required,
                    shared,
                    format: format || undefined,
                    options: type === "select" ? options.split(",").map((o) => o.trim()).filter(Boolean) : undefined,
                  },
                  { onSuccess: close },
                );
              }}
            >
              <div className="flex items-start justify-between">
                <div className="flex flex-col gap-1">
                  <Heading slot="title" className="text-section">Add column</Heading>
                  <p className="text-meta text-faint-foreground">Adds a field to the patient schema of {deptName(dept)}. Existing records get an empty value.</p>
                </div>
                <IconButton icon={XIcon} aria-label="Close" size="sm" onPress={close} className="-mr-1.5 -mt-1" />
              </div>
              <TextField label="Column name" placeholder="e.g. Referring GP" value={label} onChange={setLabel} isRequired autoFocus isInvalid={!!fields.label} errorMessage={fields.label} />
              <fieldset className="flex flex-col">
                <legend className="mb-1.5 text-body-strong">Field type</legend>
                <div className="grid grid-cols-3 gap-2">
                  {TYPES.map((t) => {
                    const I = TYPE_ICON[t.id];
                    const on = t.id === type;
                    return (
                      <button
                        key={t.id}
                        type="button"
                        aria-pressed={on}
                        onClick={() => setType(t.id)}
                        className={cx(
                          "flex h-9 items-center gap-2 rounded-control border px-2.5 text-body outline-none transition-colors focus-visible:outline-2 focus-visible:outline-ring",
                          on ? "border-primary bg-subtle ring-1 ring-primary" : "border-border bg-card hover:bg-muted",
                        )}
                      >
                        <I size={16} className={on ? "text-foreground" : "text-muted-foreground"} />
                        {t.label}
                      </button>
                    );
                  })}
                </div>
              </fieldset>
              {type === "select" ? (
                <TextField label="Options" description="Separate with commas" placeholder="CNAS, CASNOS, Private, None" value={options} onChange={setOptions} isInvalid={!!fields.options} errorMessage={fields.options} />
              ) : (
                (type === "text" || type === "number") && <TextField label="Format (optional)" placeholder="## #### #### ##" value={format} onChange={setFormat} inputClassName="font-mono" isInvalid={!!fields.format} errorMessage={fields.format} />
              )}
              <FieldRow title="Required" hint="New patients cannot be saved without it" control={<Switch aria-label="Required" isSelected={required} onChange={setRequired} />} />
              <FieldRow title="Share with network" hint="Sent with records exchanged between hospitals" control={<Switch aria-label="Share with network" isSelected={shared} onChange={setShared} />} />
              <div className="-mx-4 flex justify-end gap-2 border-t border-separator px-4 pt-4">
                <Button variant="ghost" onPress={close}>Cancel</Button>
                <Button variant="primary" type="submit" isDisabled={!label.trim() || add.isPending}>
                  {add.isPending ? "Adding…" : "Add column"}
                </Button>
              </div>
            </form>
          )}
        </Dialog>
      </Popover>
    </DialogTrigger>
  );
}
