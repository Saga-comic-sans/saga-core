import { StatusDot } from "@/components/ui/badges";
import { SectionLabel } from "@/components/ui/card";
import type { RecordEvent, Vital } from "@/mocks/types";
import { ago, time } from "@/lib/format";
import { CloudCheckIcon, FlaskIcon, NotePencilIcon, ShareNetworkIcon, SignInIcon, ChatCircleIcon, ArrowsLeftRightIcon, type Icon } from "@phosphor-icons/react";

/** Vital signs (Figma: SAGA / Hospital components › Vital sign). Values in Geist Mono so they line up. */
export function Vitals({ vitals }: { vitals: Vital[] }) {
  return (
    <section className="flex flex-col gap-2">
      <SectionLabel>Vitals · today 08:00</SectionLabel>
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {vitals.map((v) => (
          <div key={v.label} className="flex flex-col gap-1.5 rounded-[8px] border border-border bg-card px-3.5 py-3">
            <span className="text-meta text-faint-foreground">{v.label}</span>
            <span className="flex items-baseline gap-1">
              <span className="font-mono text-[22px] leading-7 tracking-tight">{v.value}</span>
              <span className="text-meta text-faint-foreground">{v.unit}</span>
            </span>
            <StatusDot tone={v.state === "critical" ? "critical" : v.state === "watch" ? "attention" : "good"} className="text-meta">
              {v.state === "normal" ? "Normal" : v.state === "watch" ? "Watch" : "Critical"} · {v.range}
            </StatusDot>
          </div>
        ))}
      </div>
    </section>
  );
}

const KIND: Record<RecordEvent["kind"], Icon> = { edit: NotePencilIcon, lab: FlaskIcon, share: ShareNetworkIcon, sync: CloudCheckIcon, admit: SignInIcon, comment: ChatCircleIcon, transfer: ArrowsLeftRightIcon };

export function TimelineList({ events }: { events: RecordEvent[] }) {
  return (
    <ol className="relative flex flex-col">
      {events.map((e, i) => {
        const I = KIND[e.kind];
        return (
          <li key={e.id} className="relative flex gap-4 pb-6">
            {i < events.length - 1 && <span className="absolute left-[15px] top-8 h-[calc(100%-28px)] w-px bg-border" aria-hidden />}
            <span className="relative z-10 flex size-8 shrink-0 items-center justify-center rounded-full border border-border bg-card"><I size={15} className={e.kind === "sync" ? "text-primary" : undefined} /></span>
            <span className="flex flex-col gap-0.5 pt-1">
              <span className="text-body"><span className="font-medium">{e.actor}</span> {e.text}</span>
              <span className="text-meta text-faint-foreground">{ago(e.at)} · {time(e.at)}{e.meta ? ` · ${e.meta}` : ""}</span>
            </span>
          </li>
        );
      })}
    </ol>
  );
}
