import { useState } from "react";
import { PlusIcon, ShieldCheckIcon, TrashIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { Checkbox, Select, TextField } from "@/components/ui/fields";
import { ErrorState, SkeletonLines } from "@/components/ui/feedback";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { useDeleteRole, useSaveRole } from "../api/mutations";
import { useRoles } from "../api/queries";
import { ACTIONS, OBJECT_TYPES, SCOPES, fromMatrix, toMatrix, type Matrix } from "../lib/catalog";
import type { Permission, Role } from "../types";

const NEW = "new";

export function RolesStep({ onNext }: { onNext: () => void }) {
  const t = useT();
  const { data: roles, isLoading, isError, refetch } = useRoles();
  const [selected, setSelected] = useState<string | null>(null);
  const current = selected === NEW ? undefined : (roles?.find((r) => r.id === selected) ?? roles?.[0]);
  const editing = selected === NEW ? NEW : current?.id;

  return (
    <section className="flex flex-col gap-4 animate-fade-up" aria-label={t("onboarding.step.roles")}>
      <p className="text-body text-muted-foreground">{t("onboarding.roles.intro")}</p>
      {isLoading && <SkeletonLines lines={6} />}
      {isError && <ErrorState onRetry={() => refetch()} />}
      {roles && (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-[220px_minmax(0,1fr)]">
          <nav aria-label={t("onboarding.roles.list")} className="flex flex-col gap-1">
            {roles.map((r) => (
              <button
                key={r.id}
                type="button"
                onClick={() => setSelected(r.id)}
                aria-current={editing === r.id ? "true" : undefined}
                className={cx("flex items-center justify-between rounded-panel px-3 py-2 text-start text-body", editing === r.id ? "bg-subtle text-foreground" : "text-muted-foreground hover:bg-subtle")}
              >
                <span className="truncate">{r.name}</span>
                <span className="text-meta text-faint-foreground">{r.permissions.length}</span>
              </button>
            ))}
            <Button variant="ghost" size="sm" icon={PlusIcon} className="justify-start" onPress={() => setSelected(NEW)}>{t("onboarding.roles.new")}</Button>
          </nav>
          <RoleEditor key={editing ?? "none"} role={current} onSaved={(r) => setSelected(r.id)} onDeleted={() => setSelected(null)} />
        </div>
      )}
      <div className="flex justify-end">
        <Button variant="primary" onPress={onNext}>{t("onboarding.continue")}</Button>
      </div>
    </section>
  );
}

function RoleEditor({ role, onSaved, onDeleted }: { role?: Role; onSaved: (r: Role) => void; onDeleted: () => void }) {
  const t = useT();
  const save = useSaveRole();
  const del = useDeleteRole();
  const [name, setName] = useState(role?.name ?? "");
  const [matrix, setMatrix] = useState<Matrix>(() => toMatrix(role?.permissions ?? []));
  const fields = isApiError(save.error, 422) ? save.error.fields ?? {} : {};
  const error = save.error && !isApiError(save.error, 422) ? (isApiError(save.error, 409) ? t("onboarding.roles.taken") : save.error.message) : null;

  const toggle = (o: Permission["objectType"], a: Permission["action"]) =>
    setMatrix((m) => {
      const actions = new Set(m[o].actions);
      if (actions.has(a)) actions.delete(a);
      else actions.add(a);
      return { ...m, [o]: { ...m[o], actions } };
    });

  return (
    <div className="flex flex-col gap-4 rounded-card border border-border bg-card p-5 shadow-island">
      <div className="flex items-end gap-3">
        <TextField className="flex-1" label={t("onboarding.roles.name")} value={name} onChange={setName} autoFocus={!role} isInvalid={!!fields.name} errorMessage={fields.name} />
        {role && (
          <Button
            variant="ghost"
            icon={TrashIcon}
            isDisabled={del.isPending}
            onPress={() => del.mutate(role.id, { onSuccess: onDeleted })}
          >
            {t("onboarding.roles.delete")}
          </Button>
        )}
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-body">
          <caption className="sr-only">{t("onboarding.roles.matrix")}</caption>
          <thead>
            <tr className="text-meta text-faint-foreground">
              <th scope="col" className="py-2 pe-3 text-start font-normal">{t("onboarding.roles.object")}</th>
              {ACTIONS.map((a) => (
                <th key={a} scope="col" className="px-2 py-2 text-center font-normal">{t(`onboarding.action.${a}`)}</th>
              ))}
              <th scope="col" className="ps-3 py-2 text-start font-normal">{t("onboarding.roles.scope")}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-separator">
            {OBJECT_TYPES.map((o) => (
              <tr key={o}>
                <th scope="row" className="py-2 pe-3 text-start font-normal">{t(`onboarding.object.${o}`)}</th>
                {ACTIONS.map((a) => (
                  <td key={a} className="px-2 py-2 text-center">
                    <Checkbox
                      aria-label={`${t(`onboarding.action.${a}`)} · ${t(`onboarding.object.${o}`)}`}
                      isSelected={matrix[o].actions.has(a)}
                      onChange={() => toggle(o, a)}
                    />
                  </td>
                ))}
                <td className="ps-3 py-2">
                  <Select
                    aria-label={`${t("onboarding.roles.scope")} · ${t(`onboarding.object.${o}`)}`}
                    className="w-36"
                    selectedKey={matrix[o].scope}
                    onSelectionChange={(k) => setMatrix((m) => ({ ...m, [o]: { ...m[o], scope: k as Permission["scope"] } }))}
                    options={SCOPES.map((s) => ({ id: s, label: t(`onboarding.scope.${s}`) }))}
                  />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {error && <p role="alert" className="text-meta text-alert">{error}</p>}
      <div className="flex items-center justify-between gap-3">
        <span className="flex items-center gap-1.5 text-meta text-faint-foreground"><ShieldCheckIcon size={14} />{t("onboarding.roles.hint")}</span>
        <Button
          variant="primary"
          isDisabled={!name.trim() || save.isPending}
          onPress={() => save.mutate({ id: role?.id, body: { name: name.trim(), permissions: fromMatrix(matrix) } }, { onSuccess: onSaved })}
        >
          {save.isPending ? t("onboarding.saving") : t("onboarding.roles.save")}
        </Button>
      </div>
    </div>
  );
}
