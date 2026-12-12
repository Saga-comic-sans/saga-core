import { ArrowCounterClockwiseIcon, PlusIcon, TrashIcon } from "@phosphor-icons/react";
import { Button, IconButton } from "@/components/ui/button";
import { TextField } from "@/components/ui/fields";
import { Tooltip } from "@/components/ui/overlays";
import { useT } from "@/i18n";
import { defaultDepartments, withIds, type DraftDepartment } from "../lib/catalog";

export function DepartmentsStep({
  drafts,
  onChange,
  fields,
  onBack,
  onNext,
}: {
  drafts: DraftDepartment[];
  onChange: (d: DraftDepartment[]) => void;
  fields: Record<string, string>;
  onBack: () => void;
  onNext: () => void;
}) {
  const t = useT();
  const named = drafts.filter((d) => d.name.trim());
  const ids = new Map(withIds(named).map((d) => [d.key, d.id]));
  const patch = (key: string, p: Partial<DraftDepartment>) => onChange(drafts.map((d) => (d.key === key ? { ...d, ...p } : d)));
  const remove = (key: string) => onChange(drafts.filter((d) => d.key !== key));
  const add = () => onChange([...drafts, { key: crypto.randomUUID(), name: "", head: "", beds: 0, floor: "" }]);
  const fieldOf = (key: string, f: string) => {
    const i = named.findIndex((d) => d.key === key);
    return i < 0 ? undefined : fields[`departments.${i}.${f}`];
  };

  return (
    <section className="flex flex-col gap-4 animate-fade-up" aria-label={t("onboarding.step.departments")}>
      <div className="flex items-start justify-between gap-4">
        <p className="text-body text-muted-foreground">{t("onboarding.departments.intro")}</p>
        <Button variant="ghost" size="sm" icon={ArrowCounterClockwiseIcon} onPress={() => onChange(defaultDepartments())}>{t("onboarding.departments.reset")}</Button>
      </div>
      {fields.departments && <p role="alert" className="text-meta text-alert">{fields.departments}</p>}
      <ul className="flex flex-col divide-y divide-separator rounded-card border border-border bg-card shadow-island">
        {drafts.length === 0 && <li className="px-5 py-6 text-body text-faint-foreground">{t("onboarding.departments.empty")}</li>}
        {drafts.map((d) => (
          <li key={d.key} className="grid grid-cols-[minmax(0,2fr)_minmax(0,2fr)_88px_minmax(0,2fr)_auto] items-start gap-3 px-5 py-3">
            <TextField
              label={t("onboarding.departments.name")}
              value={d.name}
              onChange={(name) => patch(d.key, { name })}
              description={ids.get(d.key)}
              isInvalid={!!(fieldOf(d.key, "name") ?? fieldOf(d.key, "id"))}
              errorMessage={fieldOf(d.key, "name") ?? fieldOf(d.key, "id")}
            />
            <TextField label={t("onboarding.departments.head")} value={d.head} onChange={(head) => patch(d.key, { head })} placeholder="Dr. …" />
            <TextField
              label={t("onboarding.departments.beds")}
              inputMode="numeric"
              value={String(d.beds)}
              onChange={(v) => patch(d.key, { beds: Math.max(0, Number.parseInt(v.replace(/\D/g, "") || "0", 10)) })}
            />
            <TextField label={t("onboarding.departments.floor")} value={d.floor} onChange={(floor) => patch(d.key, { floor })} placeholder={t("onboarding.departments.floorHint")} />
            <Tooltip content={t("onboarding.departments.remove", { name: d.name || "—" })}>
              <IconButton icon={TrashIcon} aria-label={t("onboarding.departments.remove", { name: d.name || "—" })} onPress={() => remove(d.key)} className="mt-7" />
            </Tooltip>
          </li>
        ))}
      </ul>
      <Button icon={PlusIcon} className="self-start" onPress={add}>{t("onboarding.departments.add")}</Button>
      <div className="flex justify-between gap-2">
        <Button onPress={onBack}>{t("onboarding.back")}</Button>
        <Button variant="primary" isDisabled={named.length === 0} onPress={onNext}>{t("onboarding.continue")}</Button>
      </div>
    </section>
  );
}
