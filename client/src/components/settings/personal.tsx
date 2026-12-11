import { useEffect, useState } from "react";
import { DesktopIcon, MoonIcon, SunIcon } from "@phosphor-icons/react";
import { Avatar } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Select, Switch, TextField } from "@/components/ui/fields";
import { SegmentedControl } from "@/components/ui/tabs";
import { Skeleton } from "@/components/ui/feedback";
import { useMe, useSettings, useUpdateMe, useUpdateSettings } from "@/hooks/queries";
import { useTheme, type ThemePref } from "@/stores/ui";
import { useLocale, type Locale } from "@/i18n";
import { deptName } from "@/lib/departments";
import { cx } from "@/lib/cx";
import { SettingRow, SettingsCard } from "./settings-ui";

export function ProfileSettings() {
  const { data: me } = useMe();
  const update = useUpdateMe();
  const { locale, setLocale } = useLocale();
  const [form, setForm] = useState({ name: "", title: "", email: "", phone: "", locale: "en" as Locale });
  useEffect(() => {
    // The interface language lives on this device (it can be picked before sign-in).
    if (me) setForm({ name: me.name, title: me.title, email: me.email, phone: me.phone, locale });
  }, [me, locale]);
  if (!me) return <Skeleton className="h-96 w-full rounded-card" />;
  const dirty = form.name !== me.name || form.title !== me.title || form.email !== me.email || form.phone !== me.phone || form.locale !== locale;
  return (
    <SettingsCard title="Profile" description="How colleagues see you across the network." action={<Button variant="primary" isDisabled={!dirty || update.isPending} onPress={() => update.mutate(form, { onSuccess: () => setLocale(form.locale) })}>{update.isPending ? "Saving…" : "Save changes"}</Button>}>
      <div className="flex items-center gap-4 px-6 py-5">
        <Avatar name={form.name || me.name} size="xl" solid />
        <div className="flex flex-col">
          <span className="text-section">{form.name || me.name}</span>
          <span className="text-meta text-faint-foreground">{me.role} · {deptName(me.departmentId)} · {me.admin ? "Network admin" : "Member"}</span>
        </div>
      </div>
      <div className="grid grid-cols-1 gap-4 px-6 py-5 sm:grid-cols-2">
        <TextField label="Full name" value={form.name} onChange={(name) => setForm((f) => ({ ...f, name }))} />
        <TextField label="Title" value={form.title} onChange={(title) => setForm((f) => ({ ...f, title }))} />
        <TextField label="Work e-mail" type="email" value={form.email} onChange={(email) => setForm((f) => ({ ...f, email }))} />
        <TextField label="Phone" type="tel" value={form.phone} onChange={(phone) => setForm((f) => ({ ...f, phone }))} inputClassName="font-mono" />
        <Select label="Language" selectedKey={form.locale} onSelectionChange={(k) => setForm((f) => ({ ...f, locale: k as Locale }))} options={[{ id: "en", label: "English" }, { id: "fr", label: "Français" }, { id: "ar", label: "العربية" }]} />
      </div>
    </SettingsCard>
  );
}

const THEMES: { id: ThemePref; label: string; icon: typeof SunIcon }[] = [
  { id: "light", label: "Light", icon: SunIcon },
  { id: "dark", label: "Dark", icon: MoonIcon },
  { id: "system", label: "System", icon: DesktopIcon },
];

export function AppearanceSettings() {
  const { theme, setTheme } = useTheme();
  return (
    <SettingsCard title="Appearance" description="Saved on this device. Night shifts usually prefer dark.">
      <div className="grid grid-cols-1 gap-4 px-6 py-6 sm:grid-cols-3" role="radiogroup" aria-label="Theme">
        {THEMES.map((t) => {
          const on = theme === t.id;
          const dark = t.id === "dark";
          return (
            <button key={t.id} type="button" role="radio" aria-checked={on} onClick={() => setTheme(t.id)} className={cx("flex flex-col gap-3 rounded-[18px] border p-3 text-left outline-none transition-colors focus-visible:outline-2 focus-visible:outline-ring", on ? "border-primary ring-1 ring-primary" : "border-border hover:bg-muted")}>
              <span className={cx("flex h-28 gap-2 overflow-hidden rounded-[12px] border border-border p-2.5", dark ? "bg-[#16181F]" : t.id === "system" ? "bg-[linear-gradient(90deg,#fff_50%,#16181F_50%)]" : "bg-white")}>
                <span className={cx("w-6 rounded-full", dark ? "bg-[#23252D]" : "bg-[#F3F4F4]")} />
                <span className="flex flex-1 flex-col gap-2">
                  <span className={cx("h-2.5 w-1/2 rounded", dark ? "bg-[#F8F8F8]" : "bg-[#16181F]")} />
                  <span className={cx("flex-1 rounded-[8px] border", dark ? "border-[#2F3032] bg-[#1E2028]" : "border-[#E4E4E4] bg-white")} />
                  <span className="h-3 w-10 rounded bg-[#00D084]" />
                </span>
              </span>
              <span className="flex items-center gap-2 text-body-strong"><t.icon size={16} />{t.label}</span>
            </button>
          );
        })}
      </div>
    </SettingsCard>
  );
}

export function NotificationSettings() {
  const { data: s } = useSettings();
  const update = useUpdateSettings();
  if (!s) return <Skeleton className="h-72 w-full rounded-card" />;
  return (
    <SettingsCard title="Notifications" description="Critical clinical alerts always reach you, whatever you choose here.">
      <SettingRow title="Critical alerts" hint="Allergies, critical patients, blood shortage. Cannot be turned off.">
        <Switch aria-label="Critical alerts" isSelected isDisabled />
      </SettingRow>
      <SettingRow title="Requests from the network" hint="Another hospital asks for blood, beds or equipment.">
        <Switch aria-label="Requests from the network" isSelected={s.notifyRequests} onChange={(v) => update.mutate({ notifyRequests: v })} />
      </SettingRow>
      <SettingRow title="Comments and mentions" hint="Someone comments on a record you follow or mentions you.">
        <Switch aria-label="Comments and mentions" isSelected={s.notifyRecords} onChange={(v) => update.mutate({ notifyRecords: v })} />
      </SettingRow>
      <SettingRow title="E-mail digest" hint="A summary of what changed in your department.">
        <SegmentedControl aria-label="Digest" value={s.digest} onChange={(v) => update.mutate({ digest: v as typeof s.digest })} items={[{ id: "off", label: "Off" }, { id: "daily", label: "Daily" }, { id: "weekly", label: "Weekly" }]} />
      </SettingRow>
    </SettingsCard>
  );
}
