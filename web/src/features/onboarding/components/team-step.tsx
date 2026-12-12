import { useState } from "react";
import { UserPlusIcon, UsersIcon } from "@phosphor-icons/react";
import { Avatar } from "@/components/ui/avatar";
import { Chip } from "@/components/ui/badges";
import { Button } from "@/components/ui/button";
import { Select, Switch, TextField } from "@/components/ui/fields";
import { EmptyState, ErrorState, SkeletonLines } from "@/components/ui/feedback";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { useInvite } from "../api/mutations";
import { useDepartments, useRoles, useStaff } from "../api/queries";
import type { InviteInput } from "../types";

export function TeamStep({ onBack, onFinish }: { onBack: () => void; onFinish: () => void }) {
  const t = useT();
  const staff = useStaff();
  const { data: roles = [] } = useRoles();
  const { data: departments = [] } = useDepartments();
  const invite = useInvite();
  const [f, setF] = useState<InviteInput>({ name: "", email: "", role: "", departmentId: "", admin: false });
  const [codes, setCodes] = useState<Record<string, string>>({});
  const role = roles.some((r) => r.name === f.role) ? f.role : (roles.find((r) => r.name !== "Administrator") ?? roles[0])?.name ?? "";
  const dept = departments.some((d) => d.id === f.departmentId) ? f.departmentId : departments[0]?.id ?? "";
  const ok = f.name.trim() && /.+@.+\..+/.test(f.email) && role && dept;
  const fields = isApiError(invite.error, 422) ? invite.error.fields ?? {} : {};
  const error = invite.error && !isApiError(invite.error, 422) ? (isApiError(invite.error, 409) ? t("onboarding.team.taken") : invite.error.message) : null;
  const deptName = (id: string) => departments.find((d) => d.id === id)?.name ?? id;

  const send = () =>
    invite.mutate(
      { ...f, name: f.name.trim(), email: f.email.trim(), role, departmentId: dept },
      {
        onSuccess: (r) => {
          if (r.code) setCodes((c) => ({ ...c, [r.staff.id]: r.code! }));
          setF({ ...f, name: "", email: "", admin: false });
        },
      },
    );

  return (
    <section className="flex flex-col gap-4 animate-fade-up" aria-label={t("onboarding.step.team")}>
      <p className="text-body text-muted-foreground">{t("onboarding.team.intro")}</p>
      <div className="flex flex-col gap-4 rounded-card border border-border bg-card p-5 shadow-island">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <TextField label={t("onboarding.team.name")} value={f.name} onChange={(name) => setF({ ...f, name })} autoFocus isInvalid={!!fields.name} errorMessage={fields.name} />
          <TextField label={t("onboarding.team.email")} type="email" value={f.email} onChange={(email) => setF({ ...f, email })} isInvalid={!!fields.email} errorMessage={fields.email} />
          <Select label={t("onboarding.team.role")} selectedKey={role} onSelectionChange={(k) => setF({ ...f, role: String(k) })} options={roles.map((r) => ({ id: r.name, label: r.name }))} />
          <Select label={t("onboarding.team.department")} selectedKey={dept} onSelectionChange={(k) => setF({ ...f, departmentId: String(k) })} options={departments.map((d) => ({ id: d.id, label: d.name }))} />
        </div>
        <Switch isSelected={!!f.admin} onChange={(admin) => setF({ ...f, admin })}>{t("onboarding.team.admin")}</Switch>
        {error && <p role="alert" className="text-meta text-alert">{error}</p>}
        <Button variant="primary" icon={UserPlusIcon} className="self-end" isDisabled={!ok || invite.isPending} onPress={send}>
          {invite.isPending ? t("onboarding.team.sending") : t("onboarding.team.send")}
        </Button>
      </div>

      <div className="flex flex-col divide-y divide-separator rounded-card border border-border bg-card shadow-island">
        {staff.isLoading && <div className="p-5"><SkeletonLines lines={3} /></div>}
        {staff.isError && <ErrorState onRetry={() => staff.refetch()} />}
        {staff.data?.length === 0 && <EmptyState icon={UsersIcon} title={t("onboarding.team.empty")} />}
        {staff.data?.map((s) => (
          <div key={s.id} className="flex items-center gap-4 px-5 py-3">
            <Avatar name={s.name} size="md" solid={s.admin} />
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="flex items-center gap-2 text-body-strong">
                {s.name}
                {s.admin && <Chip tone="neutral">{t("onboarding.team.adminChip")}</Chip>}
                {s.pending && <Chip tone="outline">{t("onboarding.team.invited")}</Chip>}
              </span>
              <span className="truncate text-meta text-faint-foreground">{s.email} · {s.role} · {deptName(s.departmentId)}</span>
            </span>
            {codes[s.id] && <span className="font-mono text-body-strong tracking-[0.3em]" aria-label={t("onboarding.team.code")}>{codes[s.id]}</span>}
          </div>
        ))}
      </div>
      <p className="text-meta text-faint-foreground">{t("onboarding.team.codeHint")}</p>

      <div className="flex justify-between gap-2">
        <Button onPress={onBack}>{t("onboarding.back")}</Button>
        <Button variant="primary" onPress={onFinish}>{t("onboarding.finish")}</Button>
      </div>
    </section>
  );
}
