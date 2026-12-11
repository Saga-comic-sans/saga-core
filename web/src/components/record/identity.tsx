import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import { ChatCircleDotsIcon, CheckIcon, DownloadSimpleIcon, ShareNetworkIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { Avatar, AvatarStack } from "@/components/ui/avatar";
import { Button, IconButton } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Chip } from "@/components/ui/badges";
import { Dialog, Tooltip } from "@/components/ui/overlays";
import { useHospitals, useShareRecord } from "@/hooks/queries";
import { deptName } from "@/lib/departments";
import { ageOf, fullName } from "@/api/patients";
import { cx } from "@/lib/cx";
import type { Patient } from "@/mocks/types";

/** Identity strip (Figma: SAGA / Hospital components › Patient header). */
export function Identity({ patient }: { patient: Patient }) {
  const navigate = useNavigate();
  const [sharing, setSharing] = useState(false);
  return (
    <Card className="no-print flex flex-wrap items-center justify-between gap-4 px-6 py-4 lg:flex-nowrap lg:gap-6">
      <div className="flex min-w-0 items-center gap-4">
        <Avatar name={fullName(patient)} size="lg" />
        <div className="flex shrink-0 flex-col">
          <span className="text-section">{fullName(patient)}</span>
          <span className="text-meta text-faint-foreground">
            {patient.sex} · {ageOf(patient.dob)} years · {deptName(patient.departmentId)}{patient.bed ? ` · Bed ${patient.bed}` : ""}
          </span>
        </div>
        <div className="ms-4 hidden min-w-0 items-center gap-2 overflow-hidden xl:flex [&>*]:shrink-0">
          <Chip tone="outline" className="font-mono">MRN {patient.mrn}</Chip>
          {patient.allergies.map((a) => (
            <Chip key={a} tone="alert" icon={<WarningCircleIcon size={13} weight="bold" />}>{a} allergy</Chip>
          ))}
          <Chip tone="outline" icon={<span className="size-2 rounded-[2px] bg-primary" />} className="hidden font-mono 2xl:inline-flex">node-03 · local</Chip>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-3 lg:shrink-0">
        <span className="flex items-center gap-2">
          <AvatarStack names={["Dr. Nadir Saidi", "Dr. Yacine Haddad"]} size="sm" />
          <span className="hidden text-meta text-muted-foreground 2xl:inline">2 editing now</span>
        </span>
        <span className="h-6 w-px bg-border" aria-hidden />
        <Tooltip content="Ask the assistant about this patient">
          <IconButton variant="outline" icon={ChatCircleDotsIcon} aria-label="Ask the assistant" onPress={() => navigate({ to: "/assistant", search: { patient: patient.id } })} />
        </Tooltip>
        <Button icon={DownloadSimpleIcon} onPress={() => window.print()}>Export PDF</Button>
        <Button icon={ShareNetworkIcon} onPress={() => setSharing(true)}>Share with hospital</Button>
        <Button variant="primary" icon={CheckIcon} onPress={() => toast.success("Entry signed", { description: `Signed by Dr. Yacine Haddad · ${patient.versions[0]?.label.replace(" · live", "")} is now locked` })}>
          Sign entry
        </Button>
      </div>
      <ShareDialog patient={patient} isOpen={sharing} onOpenChange={setSharing} />
    </Card>
  );
}

function ShareDialog({ patient, isOpen, onOpenChange }: { patient: Patient; isOpen: boolean; onOpenChange: (o: boolean) => void }) {
  const { data: hospitals = [] } = useHospitals();
  const share = useShareRecord(patient.id);
  const [pick, setPick] = useState<string>("constantine");
  return (
    <Dialog
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      title={`Share ${fullName(patient)}'s record`}
      description="Read-only for 7 days. The receiving hospital sees the record, not your patient list."
      footer={(close) => (
        <>
          <Button variant="ghost" onPress={close}>Cancel</Button>
          <Button variant="primary" icon={ShareNetworkIcon} isDisabled={share.isPending} onPress={() => share.mutate(pick, { onSuccess: close })}>
            {share.isPending ? "Sharing…" : "Share read-only"}
          </Button>
        </>
      )}
    >
      <ul className="flex flex-col gap-1.5" role="radiogroup" aria-label="Hospital">
        {hospitals.filter((h) => h.status !== "local").map((h) => {
          const shared = patient.sharedWith.includes(h.id);
          const off = h.status === "offline";
          return (
            <li key={h.id}>
              <button
                type="button"
                role="radio"
                aria-checked={pick === h.id}
                disabled={off}
                onClick={() => setPick(h.id)}
                className={cx(
                  "flex w-full items-center gap-3 rounded-[10px] border px-3.5 py-2.5 text-left outline-none transition-colors focus-visible:outline-2 focus-visible:outline-ring disabled:opacity-45",
                  pick === h.id ? "border-primary ring-1 ring-primary" : "border-border hover:bg-muted",
                )}
              >
                <span className={cx("size-2.5 rounded-full", h.status === "online" ? "bg-primary" : h.status === "syncing" ? "bg-foreground" : "border border-faint-foreground")} />
                <span className="flex flex-1 flex-col">
                  <span className="text-body-strong">{h.name}</span>
                  <span className="text-meta text-faint-foreground">{h.node} · {off ? "offline, will receive it when back" : `${h.latencyMs} ms`}</span>
                </span>
                {shared && <Chip tone="neutral">Already shared</Chip>}
              </button>
            </li>
          );
        })}
      </ul>
    </Dialog>
  );
}
