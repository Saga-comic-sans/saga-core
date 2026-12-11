import { useRef } from "react";
import { getRouteApi, Link } from "@tanstack/react-router";
import { CaretRightIcon } from "@phosphor-icons/react";
import { PageHeader } from "@/components/shell/page-header";
import { Card } from "@/components/ui/card";
import { ErrorState, Skeleton, SkeletonLines } from "@/components/ui/feedback";
import { fullName } from "@/shared/lib/patient";
import { usePatient, usePresence, useStaff } from "../api/queries";
import { Identity } from "./identity";
import { Dossier } from "./dossier";
import { SidePanel } from "./side-panel";

const route = getRouteApi("/_app/patients/$id");

/** One patient's medical record: identity, the live dossier, activity, comments and versions. */
export function RecordPage() {
  const { id } = route.useParams();
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const { data: patient, isLoading, isError, refetch } = usePatient(id);
  const { data: staff = [] } = useStaff();
  // Last keystroke in the editor; the heartbeat says "editing" when it is under 30 s old.
  const typedAt = useRef(0);
  const presence = usePresence(id, () => Date.now() - typedAt.current < 30_000);

  return (
    <>
      <PageHeader title={patient ? fullName(patient) : isLoading ? <Skeleton className="h-6 w-48" /> : "Patient"}>
        <nav aria-label="Breadcrumb" className="no-print flex items-center gap-1.5 text-meta text-faint-foreground">
          <CaretRightIcon size={12} />
          <Link to="/patients" className="hover:text-foreground">Patients</Link>
        </nav>
      </PageHeader>
      {isError && !patient ? <ErrorState onRetry={() => refetch()} /> : null}
      {isLoading && <RecordSkeleton />}
      {patient && (
        <div className="flex flex-col gap-4 animate-fade-in">
          <Identity patient={patient} present={presence.data ?? []} isSharing={!!search.share} onSharingChange={(open) => navigate({ search: open ? { share: 1 } : {}, replace: true })} />
          <div className="flex flex-col gap-4 lg:h-[calc(100dvh-230px)] lg:min-h-[620px] lg:flex-row">
            <Dossier key={patient.id} patient={patient} attending={staff.find((s) => s.id === patient.attendingId)} onTyping={() => (typedAt.current = Date.now())} />
            <SidePanel patient={patient} />
          </div>
        </div>
      )}
    </>
  );
}

function RecordSkeleton() {
  return (
    <div className="flex flex-col gap-4">
      <Card className="flex items-center gap-4 px-6 py-4">
        <Skeleton className="size-10 rounded-full" />
        <span className="flex flex-col gap-2"><Skeleton className="h-4 w-40" /><Skeleton className="h-3 w-56" /></span>
        <span className="ml-auto flex gap-2"><Skeleton className="h-9 w-28" /><Skeleton className="h-9 w-40" /><Skeleton className="h-9 w-28" /></span>
      </Card>
      <div className="flex gap-4">
        <div className="flex-1 rounded-card border border-border bg-muted p-6">
          <div className="mx-auto flex max-w-[780px] flex-col gap-5 rounded-panel border border-border bg-card px-10 py-8">
            <Skeleton className="h-3 w-48" />
            <Skeleton className="h-6 w-64" />
            <Skeleton className="h-16 w-full" />
            <SkeletonLines lines={4} />
            <SkeletonLines lines={3} />
          </div>
        </div>
        <div className="flex w-[400px] flex-col gap-3">
          <Skeleton className="h-8 w-64" />
          <Card className="flex flex-col gap-5 p-5">{Array.from({ length: 5 }, (_, i) => <SkeletonLines key={i} lines={2} />)}</Card>
        </div>
      </div>
    </div>
  );
}
