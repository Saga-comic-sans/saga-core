import { HospitalIcon } from "@phosphor-icons/react";
import { Drawer } from "@/components/ui/overlays";
import { Chip } from "@/components/ui/badges";
import { ErrorState, SkeletonLines } from "@/components/ui/feedback";
import { useNetworkHospital } from "../api/queries";

/** One hospital of the network, read live from this node (GET /hospitals/{id}). */
export function HospitalDrawer({ id, onClose }: { id: string; onClose: () => void }) {
  const { data: h, isLoading, isError, refetch } = useNetworkHospital(id);
  const rows: [string, string | number][] = h
    ? [
        ["Node", h.node],
        ["City", `${h.city}${h.wilaya ? ` · ${h.wilaya}` : ""}`],
        ["Status", h.status === "offline" ? `Offline · last seen ${Math.round(h.lastSyncMin / 60)} h ago` : `${h.status} · last sync ${h.lastSyncMin} min ago`],
        ["Latency", h.latencyMs != null ? `${h.latencyMs} ms` : "—"],
        ["Beds free", `${h.beds.free} / ${h.beds.total}`],
        ["O− units", h.oNegUnits],
        ["Ventilators", h.ventilators],
        ["Departments", h.departments],
        ["Shared resources", h.sharedResources],
        ["Shared workflows", h.sharedWorkflows],
        ["Coordinates", `${h.lat.toFixed(3)}, ${h.lng.toFixed(3)}`],
      ]
    : [];
  return (
    <Drawer isOpen onOpenChange={(o) => !o && onClose()} title={<span className="flex items-center gap-2"><HospitalIcon size={18} />{h?.name ?? "Hospital"}</span>}>
      {isError && <ErrorState onRetry={() => refetch()} />}
      {isLoading && <SkeletonLines lines={8} />}
      {h && (
        <div className="flex flex-col gap-4">
          <div className="flex gap-1.5">{h.status === "online" ? <Chip tone="green">Online</Chip> : <Chip tone="neutral">{h.status}</Chip>}</div>
          <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2.5">
            {rows.map(([k, v]) => (
              <div key={k} className="contents">
                <dt className="text-meta text-faint-foreground">{k}</dt>
                <dd className="text-body-strong tabular-nums">{v}</dd>
              </div>
            ))}
          </dl>
          <p className="text-meta text-muted-foreground">Capacity is what this hospital shares with the network; it refreshes every 15 s.</p>
        </div>
      )}
    </Drawer>
  );
}
