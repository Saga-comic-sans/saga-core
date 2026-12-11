import { useState } from "react";
import { CheckIcon, ClockIcon, XIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { Chip, StatusDot } from "@/components/ui/badges";
import { Dialog } from "@/components/ui/overlays";
import { TextField } from "@/components/ui/fields";
import { useNow } from "@/hooks/use-now";
import { countdown, time } from "@/lib/format";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { useRespondRequest } from "../api/mutations";
import { DANGER, hospitalName } from "../lib/workflows";
import type { Hospital, NetworkRequest, Workflow } from "../types";

interface ReviewDialogProps {
  request: NetworkRequest;
  workflow?: Workflow;
  hospitals: Hospital[];
  onClose: () => void;
}

export function ReviewDialog({ request, workflow, hospitals, onClose }: ReviewDialogProps) {
  const t = useT();
  const respond = useRespondRequest();
  const now = useNow(1000);
  const [note, setNote] = useState("");
  const [isDeclining, setDeclining] = useState(false);
  const c = countdown(request.dueAt, now);
  const d = DANGER[request.danger];
  const labels = new Map((workflow?.fields ?? []).map((f) => [f.id, f.label]));
  const isNoteMissing = isDeclining && !note.trim();

  return (
    <Dialog
      isOpen
      onOpenChange={(o) => !o && onClose()}
      title={request.title}
      description={t("workflows.review.from", { hospital: hospitalName(hospitals, request.fromHospitalId), time: time(request.createdAt) })}
      footer={(close) => (
        <>
          <Button
            variant="outline"
            icon={XIcon}
            isDisabled={respond.isPending || c.overdue}
            onPress={() => {
              if (!note.trim()) {
                setDeclining(true);
                return;
              }
              respond.mutate({ id: request.id, status: "declined", note: note.trim() }, { onSuccess: close });
            }}
          >
            {t("workflows.review.decline")}
          </Button>
          <Button
            variant="primary"
            icon={CheckIcon}
            isDisabled={respond.isPending || c.overdue}
            onPress={() => respond.mutate({ id: request.id, status: "accepted", note: note.trim() || undefined }, { onSuccess: close })}
          >
            {respond.isPending ? t("workflows.sending") : t("workflows.review.accept")}
          </Button>
        </>
      )}
    >
      <div className="flex flex-col gap-4">
        <div className="flex items-center gap-3">
          <StatusDot tone={d.tone}>{t(d.label)}</StatusDot>
          <Chip tone={c.overdue || request.danger === "critical" ? "alert" : "neutral"} icon={<ClockIcon size={13} />}>
            <span className="tabular-nums">{t(c.overdue ? "workflows.request.overdue" : "workflows.request.answerWithin", { time: c.text })}</span>
          </Chip>
        </div>
        {Object.keys(request.values).length > 0 ? (
          <dl className="grid grid-cols-2 gap-x-6 gap-y-3 rounded-[10px] border border-border bg-muted px-4 py-3.5">
            {Object.entries(request.values).map(([k, v]) => (
              <div key={k} className={cx("flex flex-col gap-0.5", (k === "note" || k === "question") && "col-span-2")}>
                <dt className="text-micro uppercase tracking-wide text-faint-foreground">{labels.get(k) ?? k}</dt>
                <dd className={cx("text-body-strong", k === "mrn" && "font-mono")}>{v}</dd>
              </div>
            ))}
          </dl>
        ) : null}
        {c.overdue ? <p className="text-meta text-muted-foreground">{t("workflows.review.overdue")}</p> : null}
        <TextField
          label={t("workflows.review.note")}
          description={t("workflows.review.noteHint")}
          multiline
          value={note}
          onChange={setNote}
          isInvalid={isNoteMissing}
          errorMessage={isNoteMissing ? t("workflows.review.noteRequired") : undefined}
        />
      </div>
    </Dialog>
  );
}
