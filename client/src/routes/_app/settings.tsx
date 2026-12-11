import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { BellIcon, ClipboardTextIcon, HospitalIcon, PaletteIcon, ShareNetworkIcon, ShieldCheckIcon, UserIcon, UsersIcon, type Icon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { AppearanceSettings, NotificationSettings, ProfileSettings } from "@/components/settings/personal";
import { AuditSettings, MembersSettings, NodeSettings, SecuritySettings, SyncSettings } from "@/components/settings/organisation";
import { cx } from "@/lib/cx";
import { useT, type MessageKey } from "@/i18n";

export const Route = createFileRoute("/_app/settings")({
  validateSearch: (s: Record<string, unknown>): { tab?: string } => (typeof s.tab === "string" ? { tab: s.tab } : {}),
  component: SettingsPage,
});

export const SECTIONS: { group: MessageKey | string; items: { id: string; label: MessageKey; icon: Icon; panel: () => React.ReactNode }[] }[] = [
  {
    group: "settings.you",
    items: [
      { id: "profile", label: "settings.profile", icon: UserIcon, panel: () => <ProfileSettings /> },
      { id: "notifications", label: "settings.notifications", icon: BellIcon, panel: () => <NotificationSettings /> },
      { id: "appearance", label: "settings.appearance", icon: PaletteIcon, panel: () => <AppearanceSettings /> },
      { id: "security", label: "settings.security", icon: ShieldCheckIcon, panel: () => <SecuritySettings /> },
    ],
  },
  {
    group: "CHU Alger · node-03",
    items: [
      { id: "members", label: "settings.members", icon: UsersIcon, panel: () => <MembersSettings /> },
      { id: "node", label: "settings.node", icon: HospitalIcon, panel: () => <NodeSettings /> },
      { id: "sync", label: "settings.sync", icon: ShareNetworkIcon, panel: () => <SyncSettings /> },
      { id: "audit", label: "settings.audit", icon: ClipboardTextIcon, panel: () => <AuditSettings /> },
    ],
  },
];

function SettingsPage() {
  const t = useT();
  const { tab = "profile" } = Route.useSearch();
  const navigate = useNavigate({ from: "/settings" });
  const all = SECTIONS.flatMap((s) => s.items);
  const current = all.find((i) => i.id === tab) ?? all[0];
  return (
    <>
      <PageHeader title={<PageTitle k="nav.settings" />} />
      <div className="grid grid-cols-1 gap-6 md:grid-cols-[220px_1fr] md:gap-8 lg:grid-cols-[240px_1fr]">
        <nav aria-label={t("nav.settings")} className="-mx-4 flex gap-5 overflow-x-auto px-4 md:mx-0 md:flex-col md:overflow-visible md:px-0">
          {SECTIONS.map((s) => (
            <div key={s.group} className="flex shrink-0 gap-0.5 md:flex-col">
              <span className="hidden px-3 pb-1.5 text-label text-faint-foreground md:block">{s.group.startsWith("settings.") ? t(s.group as MessageKey) : s.group}</span>
              {s.items.map((i) => {
                const on = i.id === current.id;
                return (
                  <button
                    key={i.id}
                    type="button"
                    aria-current={on ? "page" : undefined}
                    onClick={() => navigate({ search: { tab: i.id } })}
                    className={cx("flex h-9 shrink-0 items-center gap-2.5 whitespace-nowrap rounded-control px-3 text-body outline-none transition-colors focus-visible:outline-2 focus-visible:outline-ring", on ? "bg-subtle font-medium text-foreground" : "text-muted-foreground hover:bg-muted hover:text-foreground")}
                  >
                    <i.icon size={17} weight={on ? "fill" : "regular"} className={on ? "text-primary" : undefined} />
                    {t(i.label)}
                  </button>
                );
              })}
            </div>
          ))}
        </nav>
        <div key={current.id} className="flex max-w-4xl flex-col gap-5 animate-fade-up">{current.panel()}</div>
      </div>
    </>
  );
}
