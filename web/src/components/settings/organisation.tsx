import { useState } from "react";
import { MenuTrigger } from "react-aria-components";
import { toast } from "sonner";
import { ArrowCounterClockwiseIcon, DesktopIcon, DeviceMobileIcon, DotsThreeIcon, DownloadSimpleIcon, LockKeyIcon, TrashIcon, UserPlusIcon, WarningOctagonIcon } from "@phosphor-icons/react";
import { Avatar } from "@/components/ui/avatar";
import { Button, IconButton } from "@/components/ui/button";
import { Chip, StatusDot } from "@/components/ui/badges";
import { Select, Switch, TextField } from "@/components/ui/fields";
import { Dialog, Menu, MenuItem, MenuSeparator, Popover } from "@/components/ui/overlays";
import { Meter, Skeleton, SkeletonLines } from "@/components/ui/feedback";
import { useAudit, useHospitals, useInviteStaff, useRemoveStaff, useSettings, useStaff, useUpdateSettings, useUpdateStaff } from "@/hooks/queries";
import { resetDemoData } from "@/api/settings";
import { departments, deptName } from "@/lib/departments";
import { ago } from "@/lib/format";
import { downloadCsv } from "@/lib/csv";
import type { DepartmentId, StaffRole } from "@/mocks/types";
import { SettingRow, SettingsCard } from "./settings-ui";

const ROLES: StaffRole[] = ["Attending physician", "Resident", "Head nurse", "Nurse", "Head of blood bank", "Biomedical engineer", "Pharmacist", "Administrator"];

export function MembersSettings() {
  const { data: staff, isLoading } = useStaff();
  const update = useUpdateStaff();
  const remove = useRemoveStaff();
  const [inviting, setInviting] = useState(false);
  return (
    <SettingsCard title="Members" description={`${staff?.length ?? "…"} people work on node-03. Roles decide who can launch workflows.`} action={<Button variant="primary" icon={UserPlusIcon} onPress={() => setInviting(true)}>Invite member</Button>}>
      {isLoading && <div className="p-6"><SkeletonLines lines={6} /></div>}
      {staff?.map((s) => (
        <div key={s.id} className="flex items-center gap-4 px-6 py-3">
          <Avatar name={s.name} size="md" solid={s.admin} />
          <span className="flex min-w-0 flex-1 flex-col">
            <span className="flex items-center gap-2 text-body-strong">{s.name}{s.admin && <Chip tone="neutral">Admin</Chip>}</span>
            <span className="truncate text-meta text-faint-foreground">{s.email}</span>
          </span>
          <span className="w-28 text-meta text-muted-foreground">{deptName(s.departmentId)}</span>
          <StatusDot tone={s.shift === "on-shift" ? "good" : s.shift === "on-call" ? "attention" : "neutral"} className="w-24 text-meta">{s.shift === "on-shift" ? "On shift" : s.shift === "on-call" ? "On call" : "Off"}</StatusDot>
          <Select aria-label={`Role of ${s.name}`} className="w-52" selectedKey={s.role} onSelectionChange={(k) => update.mutate({ id: s.id, patch: { role: k as StaffRole } }, { onSuccess: () => toast.success(`${s.name} is now ${k}`) })} options={ROLES.map((r) => ({ id: r, label: r }))} />
          <MenuTrigger>
            <IconButton icon={DotsThreeIcon} aria-label={`More for ${s.name}`} size="sm" />
            <Popover placement="bottom end" className="w-56">
              <Menu aria-label="Member actions" onAction={(k) => { if (k === "admin") update.mutate({ id: s.id, patch: { admin: !s.admin } }); if (k === "remove") remove.mutate(s.id); }}>
                <MenuItem id="admin" icon={LockKeyIcon}>{s.admin ? "Remove admin rights" : "Make network admin"}</MenuItem>
                <MenuSeparator />
                <MenuItem id="remove" icon={TrashIcon} danger isDisabled={s.id === "s-haddad"}>Remove from node</MenuItem>
              </Menu>
            </Popover>
          </MenuTrigger>
        </div>
      ))}
      <InviteDialog isOpen={inviting} onOpenChange={setInviting} />
    </SettingsCard>
  );
}

function InviteDialog({ isOpen, onOpenChange }: { isOpen: boolean; onOpenChange: (o: boolean) => void }) {
  const invite = useInviteStaff();
  const [f, setF] = useState({ name: "", email: "", role: "Nurse" as StaffRole, departmentId: "cardiology" as DepartmentId });
  const ok = f.name.trim() && /.+@.+\..+/.test(f.email);
  return (
    <Dialog isOpen={isOpen} onOpenChange={onOpenChange} title="Invite a member" description="They get an e-mail to set a password and enrol a security key on node-03." footer={(close) => (
      <>
        <Button variant="ghost" onPress={close}>Cancel</Button>
        <Button variant="primary" isDisabled={!ok || invite.isPending} onPress={() => invite.mutate(f, { onSuccess: () => { setF({ ...f, name: "", email: "" }); close(); } })}>{invite.isPending ? "Sending…" : "Send invitation"}</Button>
      </>
    )}>
      <div className="grid grid-cols-2 gap-4">
        <TextField label="Full name" value={f.name} onChange={(name) => setF({ ...f, name })} autoFocus />
        <TextField label="Work e-mail" type="email" value={f.email} onChange={(email) => setF({ ...f, email })} />
        <Select label="Role" selectedKey={f.role} onSelectionChange={(k) => setF({ ...f, role: k as StaffRole })} options={ROLES.map((r) => ({ id: r, label: r }))} />
        <Select label="Department" selectedKey={f.departmentId} onSelectionChange={(k) => setF({ ...f, departmentId: k as DepartmentId })} options={departments.map((d) => ({ id: d.id, label: d.name }))} />
      </div>
    </Dialog>
  );
}

export function NodeSettings() {
  const { data: s } = useSettings();
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  if (!s) return <Skeleton className="h-96 w-full rounded-card" />;
  return (
    <>
      <SettingsCard title="Hospital and node" description="This SAGA node runs inside CHU Alger and keeps working without the network.">
        <SettingRow title="Hospital" hint="Public name in the network"><span className="text-body-strong">{s.hospitalName}</span></SettingRow>
        <SettingRow title="Node" hint="Identity used for mTLS and sync"><Chip tone="outline" className="font-mono">{s.node}</Chip></SettingRow>
        <SettingRow title="Software" hint="Updated automatically during the night window"><span className="text-mono">saga-node 1.8.2</span></SettingRow>
        <SettingRow title="Local storage" hint="PostgreSQL on the hospital server · 312 GB free">
          <span className="flex w-56 items-center gap-3"><Meter value={38} label="Storage used" /><span className="text-meta text-muted-foreground">38 %</span></span>
        </SettingRow>
        <div className="flex flex-wrap gap-2 px-6 py-4">
          {departments.map((d) => <Chip key={d.id} tone="neutral">{d.name} · {d.beds} beds</Chip>)}
        </div>
      </SettingsCard>
      <SettingsCard title="Demo data" description="This build runs on mock data stored in your browser.">
        <SettingRow title="Reset demo data" hint="Removes every change you made (patients, columns, workflows) and restores the original data.">
          <Button variant="destructive" icon={ArrowCounterClockwiseIcon} onPress={() => setConfirm(true)}>Reset</Button>
        </SettingRow>
      </SettingsCard>
      <Dialog isOpen={confirm} onOpenChange={setConfirm} size="sm" title="Reset demo data?" description="Your edits on this browser are deleted. This cannot be undone." footer={(close) => (
        <>
          <Button variant="ghost" onPress={close}>Cancel</Button>
          <Button variant="destructive" isDisabled={busy} onPress={async () => { setBusy(true); await resetDemoData(); window.location.reload(); }}>{busy ? "Resetting…" : "Reset everything"}</Button>
        </>
      )}>
        <p className="flex items-start gap-2 text-body text-muted-foreground"><WarningOctagonIcon size={18} className="mt-0.5 shrink-0 text-alert" />In a real deployment this action does not exist: records are never deleted, only archived.</p>
      </Dialog>
    </>
  );
}

export function SyncSettings() {
  const { data: s } = useSettings();
  const { data: hospitals = [] } = useHospitals();
  const update = useUpdateSettings();
  if (!s) return <Skeleton className="h-96 w-full rounded-card" />;
  return (
    <>
      <SettingsCard title="Network and sync" description="Every change is saved here first, then replicated to the hospitals that need it.">
        <SettingRow title="Sync interval" hint="How often outgoing changes are flushed when the link is up">
          <Select aria-label="Sync interval" className="w-40" selectedKey={String(s.syncIntervalSec)} onSelectionChange={(k) => update.mutate({ syncIntervalSec: Number(k) })} options={[[2, "2 seconds"], [5, "5 seconds"], [30, "30 seconds"], [300, "5 minutes"]].map(([v, l]) => ({ id: String(v), label: l as string }))} />
        </SettingRow>
        <SettingRow title="Share new resources by default" hint="Free beds and idle equipment are offered to the network as soon as they are added">
          <Switch aria-label="Share by default" isSelected={s.shareByDefault} onChange={(v) => update.mutate({ shareByDefault: v })} />
        </SettingRow>
        <SettingRow title="Simulate a network outage" hint="Cuts this node off: other hospitals show as offline and calls get slower. Local work continues.">
          <Switch aria-label="Simulate a network outage" isSelected={s.offlineMode} onChange={(v) => update.mutate({ offlineMode: v }, { onSuccess: () => toast(v ? "node-03 is offline" : "node-03 is back online", { description: v ? "Changes are queued and will sync when the link returns." : "Queued changes are syncing now." }) })} />
        </SettingRow>
      </SettingsCard>
      <SettingsCard title="Trusted nodes" description="Hospitals this node exchanges data with over mutual TLS.">
        {hospitals.filter((h) => h.status !== "local").map((h) => (
          <div key={h.id} className="flex items-center gap-4 px-6 py-3">
            <StatusDot tone={h.status === "online" ? "good" : h.status === "syncing" ? "attention" : "neutral"} className="w-36">{h.name}</StatusDot>
            <span className="text-mono text-muted-foreground">{h.node}</span>
            <span className="flex-1 truncate text-mono text-faint-foreground">SHA256 {h.node.replace("node-", "")}:9F:2C:{(h.lat * 10).toFixed(0)}:A1:{(h.lng * 10 + 100).toFixed(0)}:E4…</span>
            <span className="text-meta text-faint-foreground">{h.status === "offline" ? `seen ${Math.round(h.lastSyncMin / 60)} h ago` : `synced ${h.lastSyncMin} min ago`}</span>
          </div>
        ))}
      </SettingsCard>
    </>
  );
}

export function SecuritySettings() {
  const [twoFactor, setTwoFactor] = useState(true);
  return (
    <>
      <SettingsCard title="Sign-in" description="Access to patient records requires a second factor.">
        <SettingRow title="Two-factor authentication" hint="Security key or authenticator app. Required by hospital policy for record access.">
          <Switch aria-label="Two-factor authentication" isSelected={twoFactor} onChange={(v) => { setTwoFactor(v); toast(v ? "Two-factor enabled" : "Two-factor disabled", { description: v ? undefined : "Record access is read-only until it is enabled again." }); }} />
        </SettingRow>
        <SettingRow title="Password" hint="Last changed 42 days ago">
          <Button onPress={() => toast.success("Password reset link sent", { description: "Check your work e-mail." })}>Change password</Button>
        </SettingRow>
      </SettingsCard>
      <SettingsCard title="Active sessions" description="Signed-in devices on this node.">
        {[[DesktopIcon, "Workstation · Cardio B nursing station", "Chrome · this device", "Now"], [DeviceMobileIcon, "Phone · Android", "SAGA mobile", "2 h ago"], [DesktopIcon, "Laptop · Office 214", "Firefox", "Yesterday"]].map(([I, n, d, t], i) => {
          const Ic = I as typeof DesktopIcon;
          return (
            <div key={n as string} className="flex items-center gap-4 px-6 py-3.5">
              <span className="flex size-9 items-center justify-center rounded-control bg-subtle"><Ic size={18} /></span>
              <span className="flex flex-1 flex-col"><span className="text-body-strong">{n as string}</span><span className="text-meta text-faint-foreground">{d as string} · {t as string}</span></span>
              {i === 0 ? <Chip tone="green">This device</Chip> : <Button size="sm" onPress={() => toast.success("Session signed out")}>Sign out</Button>}
            </div>
          );
        })}
      </SettingsCard>
    </>
  );
}

export function AuditSettings() {
  const { data, isLoading } = useAudit();
  return (
    <SettingsCard
      title="Audit log"
      description="Every read and change of clinical data is recorded on the node and cannot be edited."
      action={<Button icon={DownloadSimpleIcon} isDisabled={!data} onPress={() => { downloadCsv("saga-node-03-audit.csv", [["When", "Who", "Action", "Target", "Node"], ...(data ?? []).map((a) => [a.at, a.actor, a.action, a.target, a.node])]); toast.success("Audit log exported"); }}>Export</Button>}
    >
      {isLoading && <div className="p-6"><SkeletonLines lines={8} /></div>}
      {data?.map((a) => (
        <div key={a.id} className="flex items-center gap-4 px-6 py-3">
          <Avatar name={a.actor} size="sm" />
          <span className="min-w-0 flex-1 truncate text-body"><span className="font-medium">{a.actor}</span> {a.action} <span className="text-muted-foreground">{a.target}</span></span>
          <span className="text-mono text-faint-foreground">{a.node}</span>
          <span className="w-24 text-right text-meta text-faint-foreground">{ago(a.at)}</span>
        </div>
      ))}
    </SettingsCard>
  );
}
