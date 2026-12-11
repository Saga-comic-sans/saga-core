import { useNavigate } from "@tanstack/react-router";
import { Button as AriaButton, DialogTrigger } from "react-aria-components";
import { BellIcon, BellSlashIcon, ClockCounterClockwiseIcon, FlowArrowIcon, NotePencilIcon, ShareNetworkIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { Popover } from "@/components/ui/overlays";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { ago } from "@/lib/format";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { useNotifications } from "../api/queries";
import { useMarkNotificationsRead } from "../api/mutations";
import type { Notification } from "../types";

const KIND_ICON = { request: FlowArrowIcon, alert: WarningCircleIcon, record: NotePencilIcon, sync: ShareNetworkIcon, system: ClockCounterClockwiseIcon } as const;

/** Header bell: the member's own and node-wide notifications, refreshed live by the event stream. */
export function NotificationBell() {
  const t = useT();
  const { data, isLoading, isError, refetch } = useNotifications();
  const mark = useMarkNotificationsRead();
  const navigate = useNavigate();
  const unread = data?.unread ?? 0;
  const open = (n: Notification) => {
    if (!n.read) mark.mutate([n.id]);
    if (n.href) navigate({ to: n.href });
  };
  return (
    <DialogTrigger>
      <AriaButton
        aria-label={unread ? t("notifications.bellUnread", { n: unread }) : t("notifications.title")}
        className="relative flex size-9 items-center justify-center rounded-full outline-none transition-colors data-[hovered]:bg-subtle data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring"
      >
        <BellIcon size={20} />
        {unread > 0 && (
          <span className="absolute end-1 top-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-primary px-1 text-micro text-primary-foreground ring-2 ring-background">{unread}</span>
        )}
      </AriaButton>
      <Popover placement="bottom end" className="w-[380px]">
        <div className="flex items-center justify-between px-4 pb-2 pt-3.5">
          <span className="text-section">{t("notifications.title")}</span>
          <AriaButton
            isDisabled={!unread || mark.isPending}
            onPress={() => mark.mutate(undefined)}
            className="rounded-control px-2 py-1 text-chip text-muted-foreground outline-none data-[hovered]:bg-subtle data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring data-[disabled]:opacity-40"
          >
            {t("notifications.markAllRead")}
          </AriaButton>
        </div>
        {isError ? (
          <ErrorState title={t("notifications.error")} onRetry={() => refetch()} className="py-8" />
        ) : data && data.items.length === 0 ? (
          <EmptyState icon={BellSlashIcon} title={t("notifications.empty")} className="py-8" />
        ) : (
          <ul className="max-h-[420px] overflow-y-auto px-1.5 pb-1.5">
            {isLoading &&
              Array.from({ length: 4 }, (_, i) => (
                <li key={i} className="flex gap-3 px-2.5 py-3">
                  <Skeleton className="size-8 rounded-full" />
                  <span className="flex flex-1 flex-col gap-2"><Skeleton className="h-3 w-3/4" /><Skeleton className="h-3 w-1/2" /></span>
                </li>
              ))}
            {data?.items.map((n) => {
              const I = KIND_ICON[n.kind];
              return (
                <li key={n.id}>
                  <AriaButton onPress={() => open(n)} className="flex w-full gap-3 rounded-[10px] px-2.5 py-2.5 text-start outline-none data-[hovered]:bg-subtle data-[focus-visible]:bg-subtle">
                    <span className={cx("mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-full", n.kind === "alert" ? "bg-alert-soft text-alert" : "bg-subtle")}>
                      <I size={16} />
                    </span>
                    <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                      <span className={cx("text-body", !n.read && "font-medium")}>{n.title}</span>
                      <span className="line-clamp-2 text-meta text-faint-foreground">{n.body}</span>
                      <span className="text-micro text-faint-foreground">{ago(n.at)}</span>
                    </span>
                    {!n.read && <span role="img" className="mt-2 size-2 shrink-0 rounded-full bg-primary" aria-label={t("notifications.unread")} />}
                  </AriaButton>
                </li>
              );
            })}
          </ul>
        )}
      </Popover>
    </DialogTrigger>
  );
}
