import { Focusable } from "react-aria-components";
import { StatusDot } from "@/components/ui/badges";
import { Tooltip } from "@/components/ui/overlays";
import { useT } from "@/i18n";
import { useLiveStatus } from "@/shared/stores/live-store";

/** Header sync state of the live-update stream (web/DESIGN.md: offline is a state, not an error). */
export function LiveStatus() {
  const t = useT();
  const status = useLiveStatus((s) => s.status);
  const label = t(status === "live" ? "live.live" : status === "offline" ? "live.offline" : "live.connecting");
  return (
    <Tooltip content={t(status === "offline" ? "live.offlineHint" : "live.liveHint")}>
      <Focusable>
        <span tabIndex={0} role="status" aria-live="polite" className="flex items-center rounded-control px-1.5 py-1 text-meta text-muted-foreground outline-none focus-visible:outline-2 focus-visible:outline-ring">
          <StatusDot tone={status === "live" ? "good" : "attention"} pulse={status !== "live"}>
            <span className={status === "live" ? "sr-only sm:not-sr-only" : undefined}>{label}</span>
          </StatusDot>
        </span>
      </Focusable>
    </Tooltip>
  );
}
