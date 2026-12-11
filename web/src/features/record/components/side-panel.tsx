import { useState } from "react";
import { toast } from "sonner";
import { ArrowBendUpLeftIcon, ArrowCounterClockwiseIcon, ChatCircleIcon, CheckCircleIcon, LockSimpleIcon } from "@phosphor-icons/react";
import { Avatar } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Chip } from "@/components/ui/badges";
import { EmptyState } from "@/components/ui/feedback";
import { TextField } from "@/components/ui/fields";
import { Tabs } from "@/components/ui/tabs";
import { ago } from "@/lib/format";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { usePatient } from "../api/queries";
import { useAddComment, useResolveComment, useRestoreVersion } from "../api/mutations";
import type { Patient, RecordComment } from "../types";
import { TimelineList } from "./vitals";

/** Activity · Comments · Versions (Figma: Patient record › right column). */
export function SidePanel({ patient }: { patient: Patient }) {
  const t = useT();
  const [tab, setTab] = useState("activity");
  const [draft, setDraft] = useState("");
  const add = useAddComment(patient.id);
  const resolve = useResolveComment(patient.id);
  const restore = useRestoreVersion(patient.id);
  const { refetch } = usePatient(patient.id);
  const handleRestore = (versionId: string) =>
    restore.mutate(versionId, {
      onError: (e) => {
        if (isApiError(e, 409)) toast.error(t("record.restoreConflict"), { action: { label: t("record.reload"), onClick: () => refetch() } });
      },
    });
  return (
    <aside className="no-print flex w-full shrink-0 flex-col gap-3 lg:w-[360px] xl:w-[400px]" aria-label="Record activity">
      <div className="border-b border-separator">
        <Tabs
          aria-label="Record side panel"
          selectedKey={tab}
          onSelectionChange={setTab}
          items={[
            { id: "activity", label: "Activity", count: patient.events.length },
            { id: "comments", label: "Comments", count: patient.comments.filter((c) => !c.resolved).length },
            { id: "versions", label: "Versions", count: patient.versions.length },
          ]}
        />
      </div>
      {tab === "activity" && (
        <Card className="px-5 pb-1 pt-5 animate-fade-in">
          {patient.events.length ? <TimelineList events={patient.events.slice(0, 6)} /> : <EmptyState icon={ChatCircleIcon} title={t("record.activity.empty")} />}
        </Card>
      )}
      {tab === "comments" && (
        <div className="flex flex-col gap-3 animate-fade-in">
          <Card className="flex flex-col gap-3 p-4">
            <TextField aria-label="New comment" multiline placeholder="Comment on this record. Use @ to mention a colleague." value={draft} onChange={setDraft} inputClassName="min-h-20" />
            <div className="flex justify-end">
              <Button size="sm" variant="primary" isDisabled={!draft.trim() || add.isPending} onPress={() => add.mutate({ body: draft.trim() }, { onSuccess: () => setDraft("") })}>
                {add.isPending ? "Posting…" : "Comment"}
              </Button>
            </div>
          </Card>
          {patient.comments.length === 0 && <EmptyState icon={ChatCircleIcon} title="No comments yet" description="Comments stay on this node and travel with the record when it is shared." />}
          {patient.comments.map((c) => (
            <Card key={c.id} className={cx("flex flex-col gap-2.5 p-4 animate-fade-up", c.resolved && "opacity-60")}>
              <div className="flex items-center gap-2">
                <Avatar name={c.author} size="sm" solid />
                <span className="text-body-strong">{c.author}</span>
                <span className="flex-1 text-meta text-faint-foreground">on {c.section} · {ago(c.at)}</span>
                <Button size="sm" variant="ghost" icon={CheckCircleIcon} isDisabled={resolve.isPending} onPress={() => resolve.mutate({ commentId: c.id, resolved: !c.resolved })}>
                  {c.resolved ? t("record.comments.reopen") : t("record.comments.resolve")}
                </Button>
              </div>
              <p className="text-body">{c.body}</p>
              {c.replies.length > 0 && (
                <ul className="flex flex-col gap-2 border-s border-separator ps-3">
                  {c.replies.map((r) => (
                    <li key={r.id} className="flex flex-col gap-0.5">
                      <span className="text-meta text-faint-foreground"><span className="font-medium text-foreground">{r.author}</span> · {ago(r.at)}</span>
                      <span className="text-body">{r.body}</span>
                    </li>
                  ))}
                </ul>
              )}
              <Reply patientId={patient.id} comment={c} />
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
              {v.signed ? <Chip tone="outline" icon={<LockSimpleIcon size={12} />}>{t("record.signed")}</Chip> : null}
              {i > 0 && (
                <Button size="sm" variant="ghost" icon={ArrowCounterClockwiseIcon} isDisabled={restore.isPending} onPress={() => handleRestore(v.id)}>
                  Restore
                </Button>
              )}
            </div>
          ))}
        </Card>
      )}
    </aside>
  );
}

/** "Reply" opens a small box under the comment; a reply has the comment as parent. */
function Reply({ patientId, comment }: { patientId: string; comment: RecordComment }) {
  const t = useT();
  const add = useAddComment(patientId);
  const [isOpen, setOpen] = useState(false);
  const [draft, setDraft] = useState("");
  if (!isOpen) {
    return (
      <div>
        <Button size="sm" variant="ghost" icon={ArrowBendUpLeftIcon} onPress={() => setOpen(true)}>{t("record.comments.reply")}</Button>
      </div>
    );
  }
  const send = () =>
    add.mutate(
      { body: draft.trim(), parentId: comment.id },
      {
        onSuccess: () => {
          setDraft("");
          setOpen(false);
        },
      },
    );
  return (
    <div className="flex flex-col gap-2 border-s border-separator ps-3">
      <TextField aria-label={t("record.comments.replyTo", { name: comment.author })} multiline autoFocus placeholder={t("record.comments.replyTo", { name: comment.author })} value={draft} onChange={setDraft} inputClassName="min-h-16" />
      <div className="flex justify-end gap-2">
        <Button size="sm" variant="ghost" onPress={() => setOpen(false)}>{t("record.cancel")}</Button>
        <Button size="sm" variant="primary" isDisabled={!draft.trim() || add.isPending} onPress={send}>
          {add.isPending ? t("record.comments.posting") : t("record.comments.reply")}
        </Button>
      </div>
    </div>
  );
}
