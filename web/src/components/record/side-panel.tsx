import { useState } from "react";
import { toast } from "sonner";
import { ArrowCounterClockwiseIcon, ChatCircleIcon } from "@phosphor-icons/react";
import { Avatar } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { EmptyState } from "@/components/ui/feedback";
import { TextField } from "@/components/ui/fields";
import { Tabs } from "@/components/ui/tabs";
import { useAddComment } from "@/hooks/queries";
import { ago } from "@/lib/format";
import type { Patient } from "@/mocks/types";
import { TimelineList } from "./vitals";

/** Activity · Comments · Versions (Figma: Patient record › right column). */
export function SidePanel({ patient }: { patient: Patient }) {
  const [tab, setTab] = useState("activity");
  const [draft, setDraft] = useState("");
  const add = useAddComment(patient.id);
  return (
    <aside className="no-print flex w-full shrink-0 flex-col gap-3 lg:w-[360px] xl:w-[400px]" aria-label="Record activity">
      <div className="border-b border-separator">
        <Tabs
          aria-label="Record side panel"
          selectedKey={tab}
          onSelectionChange={setTab}
          items={[
            { id: "activity", label: "Activity", count: patient.events.length },
            { id: "comments", label: "Comments", count: patient.comments.length },
            { id: "versions", label: "Versions", count: patient.versions.length },
          ]}
        />
      </div>
      {tab === "activity" && (
        <Card className="px-5 pb-1 pt-5 animate-fade-in">
          <TimelineList events={patient.events.slice(0, 6)} />
        </Card>
      )}
      {tab === "comments" && (
        <div className="flex flex-col gap-3 animate-fade-in">
          <Card className="flex flex-col gap-3 p-4">
            <TextField aria-label="New comment" multiline placeholder="Comment on this record. Use @ to mention a colleague." value={draft} onChange={setDraft} inputClassName="min-h-20" />
            <div className="flex justify-end">
              <Button size="sm" variant="primary" isDisabled={!draft.trim() || add.isPending} onPress={() => add.mutate(draft.trim(), { onSuccess: () => setDraft("") })}>
                {add.isPending ? "Posting…" : "Comment"}
              </Button>
            </div>
          </Card>
          {patient.comments.length === 0 && <EmptyState icon={ChatCircleIcon} title="No comments yet" description="Comments stay on this node and travel with the record when it is shared." />}
          {patient.comments.map((c) => (
            <Card key={c.id} className="flex flex-col gap-2.5 p-4 animate-fade-up">
              <div className="flex items-center gap-2">
                <Avatar name={c.author} size="sm" solid />
                <span className="text-body-strong">{c.author}</span>
                <span className="text-meta text-faint-foreground">on {c.section} · {ago(c.at)}</span>
              </div>
              <p className="text-body">{c.body}</p>
            </Card>
          ))}
        </div>
      )}
      {tab === "versions" && (
        <Card className="divide-y divide-separator overflow-hidden animate-fade-in">
          {patient.versions.map((v, i) => (
            <div key={v.id} className="flex items-center gap-3 px-5 py-3.5">
              <span className="w-24 text-mono">{v.label}</span>
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="truncate text-body">{v.summary}</span>
                <span className="text-meta text-faint-foreground">{v.author} · {ago(v.at)}</span>
              </span>
              {i > 0 && <Button size="sm" variant="ghost" icon={ArrowCounterClockwiseIcon} onPress={() => toast.success(`Restored ${v.label} as a new version`, { description: "Nothing is overwritten: the current text stays in the history." })}>Restore</Button>}
            </div>
          ))}
        </Card>
      )}
    </aside>
  );
}
