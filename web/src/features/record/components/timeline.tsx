import type { RecordEvent } from "@/mocks/types";
import { TimelineList } from "./vitals";

export function Timeline({ events }: { events: RecordEvent[] }) {
  return (
    <div className="mx-auto mb-6 max-w-[780px] rounded-panel border border-border bg-card px-8 py-7 animate-fade-up">
      <h3 className="mb-5 text-section">Timeline</h3>
      <TimelineList events={events} />
    </div>
  );
}
