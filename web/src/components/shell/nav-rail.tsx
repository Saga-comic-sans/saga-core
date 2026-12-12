import { Link, useNavigate } from "@tanstack/react-router";
import { Button as AriaButton } from "react-aria-components";
import {
  ChartLineUpIcon,
  ChatCircleDotsIcon,
  FirstAidKitIcon,
  FlowArrowIcon,
  GearIcon,
  MapTrifoldIcon,
  MoonIcon,
  PlusIcon,
  SignOutIcon,
  SunIcon,
  UsersIcon,
  VirusIcon,
  type Icon, BrainIcon } from "@phosphor-icons/react";
import { LogoMark } from "@/components/brand/logo";
import { Avatar } from "@/components/ui/avatar";
import { Tooltip } from "@/components/ui/overlays";
import { Kbd } from "@/components/ui/badges";
import { useRequests } from "@/features/workflows";
import { useMe, useSignOut } from "@/features/auth";
import { useCan, WHOLE_HOSPITAL } from "@/shared/lib/use-can";
import { useLiveAlertCount } from "@/features/surveillance";
import { useTheme } from "@/stores/ui";
import { cx } from "@/lib/cx";
import { useT, type MessageKey } from "@/i18n";
import { LanguageSwitcher } from "@/shared/components/common/language-switcher";

const NAV: { to: "/patients" | "/resources" | "/analytics" | "/network" | "/surveillance" | "/workflows" | "/federated" | "/assistant"; label: MessageKey; icon: Icon; key: string }[] = [
  { to: "/patients", label: "nav.patients", icon: UsersIcon, key: "P" },
  { to: "/resources", label: "nav.resources", icon: FirstAidKitIcon, key: "R" },
  { to: "/analytics", label: "nav.analytics", icon: ChartLineUpIcon, key: "A" },
  { to: "/network", label: "nav.network", icon: MapTrifoldIcon, key: "N" },
  { to: "/surveillance", label: "nav.surveillance", icon: VirusIcon, key: "O" },
  { to: "/workflows", label: "nav.workflows", icon: FlowArrowIcon, key: "W" },
  { to: "/federated", label: "nav.federated", icon: BrainIcon, key: "F" },
  { to: "/assistant", label: "nav.assistant", icon: ChatCircleDotsIcon, key: "I" },
];

const item =
  "group relative flex size-9 shrink-0 items-center justify-center rounded-full md:size-10 text-foreground outline-none transition-colors hover:bg-foreground/5 focus-visible:outline-2 focus-visible:outline-ring";

function NavItem({ to, label, icon: I, shortcut, badge }: { to: string; label: string; icon: Icon; shortcut?: string; badge?: number }) {
  return (
    <Tooltip
      placement="end"
      content={
        <span className="flex items-center gap-2">
          {label}
          {shortcut && <Kbd className="border-transparent bg-background/15 text-background">G {shortcut}</Kbd>}
        </span>
      }
    >
      <Link to={to} aria-label={label} className={item} activeProps={{ "aria-current": "page" }}>
        {({ isActive }) => (
          <>
            <I size={22} weight={isActive ? "fill" : "regular"} className={isActive ? "text-primary" : undefined} />
            {isActive && <span className="absolute inset-x-0 -bottom-[5px] mx-auto h-1 w-5 rounded-full bg-primary md:inset-x-auto md:-end-[11px] md:bottom-auto md:top-1/2 md:mx-0 md:h-6 md:w-1 md:-translate-y-1/2" aria-hidden />}
            {!!badge && (
              <span className="absolute end-0.5 top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-primary px-1 text-micro text-primary-foreground ring-2 ring-card">
                {badge}
              </span>
            )}
          </>
        )}
      </Link>
    </Tooltip>
  );
}

export function NavRail() {
  const t = useT();
  const navigate = useNavigate();
  const { theme, setTheme } = useTheme();
  const { data: me } = useMe();
  const signOut = useSignOut();
  const { data: requests } = useRequests();
  const pending = requests?.filter((r) => (r.direction === "incoming" || r.internal) && r.status === "pending").length ?? 0;
  const can = useCan();
  // Surveillance and the assistant read every patient of the hospital: hospital scope, like the server rule.
  const wholeHospital = can("read", "patient", WHOLE_HOSPITAL);
  const { data: liveAlerts = 0 } = useLiveAlertCount(wholeHospital);
  const dark = theme === "dark" || (theme === "system" && typeof window !== "undefined" && window.matchMedia("(prefers-color-scheme: dark)").matches);

  return (
    <nav aria-label={t("nav.main")} className="fixed inset-x-3 bottom-3 z-30 flex md:inset-x-auto md:bottom-6 md:start-6 md:top-6 md:w-[60px] md:flex-col md:justify-between">
      <div className="glass glass-specular flex flex-1 items-center justify-between gap-1 rounded-full px-3 py-2 md:flex-none md:flex-col md:justify-start md:gap-1.5 md:px-2.5 md:py-4">
        <Link to="/patients" aria-label={t("nav.home")} className="mb-3 hidden rounded-[6px] outline-none focus-visible:outline-2 focus-visible:outline-ring md:block">
          <LogoMark size={26} className="text-foreground" />
        </Link>
        {NAV.filter((n) => wholeHospital || (n.to !== "/surveillance" && n.to !== "/assistant")).map((n) => (
          <NavItem key={n.to} to={n.to} label={t(n.label)} icon={n.icon} shortcut={n.key} badge={n.to === "/workflows" ? pending : n.to === "/surveillance" ? liveAlerts : undefined} />
        ))}
        <NavItem to="/settings" label={t("nav.settings")} icon={GearIcon} shortcut="S" />
        <Tooltip placement="end" content={t("nav.newPatient")}>
          <AriaButton
            aria-label={t("nav.newPatient")}
            onPress={() => navigate({ to: "/patients", search: { new: 1 } })}
            className="flex size-9 shrink-0 items-center md:mt-2 justify-center rounded-full bg-primary text-primary-foreground outline-none transition-transform data-[pressed]:scale-95 data-[hovered]:shadow-island data-[focus-visible]:outline-2 data-[focus-visible]:outline-offset-2 data-[focus-visible]:outline-ring"
          >
            <PlusIcon size={18} weight="bold" />
          </AriaButton>
        </Tooltip>
      </div>

      <div className="glass glass-specular hidden flex-col items-center gap-1.5 rounded-full px-2.5 py-3.5 md:flex">
        <Tooltip placement="end" content={me ? `${me.name} · ${me.title}` : t("nav.profile")}>
          <Link to="/settings" search={{ tab: "profile" }} aria-label={t("nav.profile")} className={cx(item, "hover:bg-transparent")}>
            {me ? <Avatar name={me.name} size="md" solid /> : <span className="size-8 rounded-full skeleton" />}
          </Link>
        </Tooltip>
        <span className="my-1 h-px w-6 bg-border" aria-hidden />
        <Tooltip placement="end" content={dark ? t("nav.lightMode") : t("nav.darkMode")}>
          <AriaButton aria-label={dark ? t("nav.lightMode") : t("nav.darkMode")} onPress={() => setTheme(dark ? "light" : "dark")} className={item}>
            {dark ? <SunIcon size={22} /> : <MoonIcon size={22} />}
          </AriaButton>
        </Tooltip>
        <LanguageSwitcher variant="rail" />
        <Tooltip placement="end" content={t("nav.signOut")}>
          <AriaButton
            aria-label={t("nav.signOut")}
            isDisabled={signOut.isPending}
            onPress={() => signOut.mutate(undefined, { onSettled: () => navigate({ to: "/login" }) })}
            className={item}
          >
            <SignOutIcon size={22} />
          </AriaButton>
        </Tooltip>
      </div>
    </nav>
  );
}
