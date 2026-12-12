import { useState, type ReactElement } from "react";
import { getRouteApi } from "@tanstack/react-router";
import { MenuTrigger } from "react-aria-components";
import { toast } from "sonner";
import { ArrowCounterClockwiseIcon, ClipboardTextIcon, DesktopIcon, DotsThreeIcon, DownloadSimpleIcon, LockKeyIcon, ShareNetworkIcon, TrashIcon, UserPlusIcon, UsersIcon, WarningOctagonIcon } from "@phosphor-icons/react";
import { Avatar } from "@/components/ui/avatar";
import { Button, IconButton } from "@/components/ui/button";
import { Chip, StatusDot } from "@/components/ui/badges";
import { Select, Switch, TextField } from "@/components/ui/fields";
import { Dialog, Menu, MenuItem, MenuSeparator, Popover } from "@/components/ui/overlays";
import { EmptyState, ErrorState, Meter, Skeleton, SkeletonLines } from "@/components/ui/feedback";
import { Pagination } from "@/components/ui/pagination";
import { ago } from "@/lib/format";
import { downloadCsv } from "@/shared/lib/download";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { useAuditPage, useAuditVerify, useDepartments, useHospitals, useMe, useRoleNames, useSessions, useSettings, useStaff } from "../api/queries";
import { useChangePassword, useInviteStaff, useRemoveStaff, useResetDemoData, useRevokeSession, useUpdateDepartment, useUpdateSettings, useUpdateStaff } from "../api/mutations";
import type { Department, InviteInput } from "../types";
import { SettingRow, SettingsCard } from "./settings-ui";

const route = getRouteApi("/_app/settings");

function Why({ reason, children }: { reason?: string; children: ReactElement }) {
  return reason ? <span title={reason}>{children}</span> : children;
}

export function MembersSettings() {
  const t = useT();
  const { data: staff, isLoading, isError, refetch } = useStaff();
  const { data: me } = useMe();
  const { data: roles = [] } = useRoleNames();
  const { data: departments = [] } = useDepartments();
  const update = useUpdateStaff();
  const remove = useRemoveStaff();
  const [inviting, setInviting] = useState(false);
  const adminOnly = me?.admin ? undefined : t("settings.adminOnly");
  const deptName = (id: string) => departments.find((d) => d.id === id)?.name ?? id;
  return (
    <SettingsCard
      title="Members"
      description={`${staff?.length ?? "…"} people work on this node. Roles decide who can launch workflows.`}
      action={<Why reason={adminOnly}><Button variant="primary" icon={UserPlusIcon} isDisabled={!!adminOnly} onPress={() => setInviting(true)}>Invite member</Button></Why>}
    >
      {isLoading && <div className="p-6"><SkeletonLines lines={6} /></div>}
      {isError && <ErrorState onRetry={() => refetch()} />}
      {staff?.length === 0 && <EmptyState icon={UsersIcon} title={t("settings.membersEmpty")} description={t("settings.membersEmptyHint")} />}
      {staff?.map((s) => {
        const self = s.id === me?.id;
        return (
          <div key={s.id} className="flex items-center gap-4 px-6 py-3">
            <Avatar name={s.name} size="md" solid={s.admin} />
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="flex items-center gap-2 text-body-strong">{s.name}{s.admin && <Chip tone="neutral">Admin</Chip>}{s.pending && <Chip tone="outline">Invited</Chip>}</span>
              <span className="truncate text-meta text-faint-foreground">{s.email}</span>
            </span>
            <span className="w-28 text-meta text-muted-foreground">{deptName(s.departmentId)}</span>
            <StatusDot tone={s.shift === "on-shift" ? "good" : s.shift === "on-call" ? "attention" : "neutral"} className="w-24 text-meta">{s.shift === "on-shift" ? "On shift" : s.shift === "on-call" ? "On call" : "Off"}</StatusDot>
            <Why reason={adminOnly}>
              <Select
                aria-label={`Role of ${s.name}`}
                className="w-52"
                isDisabled={!!adminOnly}
                selectedKey={s.role}
                onSelectionChange={(k) => update.mutate({ id: s.id, patch: { role: String(k) } }, { onSuccess: () => toast.success(`${s.name} is now ${k}`) })}
                options={roles.map((r) => ({ id: r, label: r }))}
              />
            </Why>
            <MenuTrigger>
              <IconButton icon={DotsThreeIcon} aria-label={`More for ${s.name}`} size="sm" isDisabled={!!adminOnly} />
              <Popover placement="bottom end" className="w-56">
                <Menu aria-label="Member actions" onAction={(k) => { if (k === "admin") update.mutate({ id: s.id, patch: { admin: !s.admin } }); if (k === "remove") remove.mutate(s.id); }}>
                  <MenuItem id="admin" icon={LockKeyIcon} isDisabled={self && s.admin}>{s.admin ? "Remove admin rights" : "Make network admin"}</MenuItem>
                  <MenuSeparator />
                  <MenuItem id="remove" icon={TrashIcon} danger isDisabled={self}>Remove from node</MenuItem>
                </Menu>
              </Popover>
            </MenuTrigger>
          </div>
        );
      })}
      <InviteDialog isOpen={inviting} onOpenChange={setInviting} roles={roles} departments={departments} />
    </SettingsCard>
  );
}

function InviteDialog({ isOpen, onOpenChange, roles, departments }: { isOpen: boolean; onOpenChange: (o: boolean) => void; roles: string[]; departments: { id: string; name: string }[] }) {
  const t = useT();
  const invite = useInviteStaff();
  const [f, setF] = useState<InviteInput>({ name: "", email: "", role: "Nurse", departmentId: "cardiology" });
  const [code, setCode] = useState<string | null>(null);
  const ok = f.name.trim() && /.+@.+\..+/.test(f.email);
  const fields = isApiError(invite.error, 422) ? invite.error.fields ?? {} : {};
  const error = invite.error && !isApiError(invite.error, 422) ? (isApiError(invite.error, 409) ? "Someone on this node already uses this e-mail." : invite.error.message) : null;
  const close = (o: boolean) => {
    onOpenChange(o);
    if (!o) {
      setCode(null);
      invite.reset();
    }
  };
  return (
    <Dialog
      isOpen={isOpen}
      onOpenChange={close}
      title="Invite a member"
      description="They join this node with a six-digit code and choose their password."
      footer={(done) =>
        code !== null ? (
          <Button variant="primary" onPress={done}>Done</Button>
        ) : (
          <>
            <Button variant="ghost" onPress={done}>Cancel</Button>
            <Button
              variant="primary"
              isDisabled={!ok || invite.isPending}
              onPress={() => invite.mutate({ ...f, name: f.name.trim(), email: f.email.trim() }, { onSuccess: (r) => { setF({ ...f, name: "", email: "" }); setCode(r.code ?? ""); } })}
            >
              {invite.isPending ? "Sending…" : "Send invitation"}
            </Button>
          </>
        )
      }
    >
      {code !== null ? (
        <div className="flex flex-col gap-2">
          <span className="text-body-strong">{t("settings.inviteCode")}</span>
          {code ? <span className="font-mono text-[28px] tracking-[0.3em]">{code}</span> : null}
          <span className="text-meta text-faint-foreground">{code ? t("settings.inviteCodeHint") : t("settings.inviteSent")}</span>
        </div>
      ) : (
        <div className="grid grid-cols-2 gap-4">
          <TextField label="Full name" value={f.name} onChange={(name) => setF({ ...f, name })} autoFocus isInvalid={!!fields.name} errorMessage={fields.name} />
          <TextField label="Work e-mail" type="email" value={f.email} onChange={(email) => setF({ ...f, email })} isInvalid={!!fields.email} errorMessage={fields.email} />
          <Select label="Role" selectedKey={f.role} onSelectionChange={(k) => setF({ ...f, role: String(k) })} options={roles.map((r) => ({ id: r, label: r }))} />
          <Select label="Department" selectedKey={f.departmentId} onSelectionChange={(k) => setF({ ...f, departmentId: String(k) })} options={departments.map((d) => ({ id: d.id, label: d.name }))} />
          {error && <p role="alert" className="col-span-2 text-meta text-alert">{error}</p>}
        </div>
      )}
    </Dialog>
  );
}

export function NodeSettings() {
  const t = useT();
  const { data: s, isError, refetch } = useSettings();
  const { data: departments, isError: deptError, refetch: refetchDepts } = useDepartments();
  const { data: me } = useMe();
  const reset = useResetDemoData();
  const [confirm, setConfirm] = useState(false);
  if (isError) return <ErrorState onRetry={() => refetch()} />;
  if (!s) return <Skeleton className="h-96 w-full rounded-card" />;
  const adminOnly = me?.admin ? undefined : t("settings.adminOnly");
  return (
    <>
      <SettingsCard title="Hospital and node" description={`This SAGA node runs inside ${s.hospitalName} and keeps working without the network.`}>
        <SettingRow title="Hospital" hint="Public name in the network"><span className="text-body-strong">{s.hospitalName}</span></SettingRow>
        <SettingRow title="Node" hint="Identity used for mTLS and sync"><Chip tone="outline" className="font-mono">{s.node}</Chip></SettingRow>
        <SettingRow title="Software" hint="Updated automatically during the night window"><span className="text-mono">saga-node 1.8.2</span></SettingRow>
        <SettingRow title="Local storage" hint="PostgreSQL on the hospital server · 312 GB free">
          <span className="flex w-56 items-center gap-3"><Meter value={38} label="Storage used" /><span className="text-meta text-muted-foreground">38 %</span></span>
        </SettingRow>
      </SettingsCard>
      <SettingsCard title={t("settings.departments")} description={t("settings.departmentsHint")}>
        {deptError && <ErrorState className="w-full py-6" onRetry={() => refetchDepts()} />}
        {!departments && !deptError && <Skeleton className="m-6 h-7" />}
        {departments?.length === 0 && <span className="px-6 py-4 text-meta text-faint-foreground">{t("settings.departmentsEmpty")}</span>}
        {departments?.map((d) => <DepartmentRow key={d.id} d={d} adminOnly={adminOnly} />)}
      </SettingsCard>
      <SettingsCard title="Demo data" description="Demo nodes (SAGA_DEMO=1) can be put back to the seeded data.">
        <SettingRow title="Reset demo data" hint="Truncates this node's database and runs the demo seeder again. Every change since is lost.">
          <Why reason={adminOnly}><Button variant="destructive" icon={ArrowCounterClockwiseIcon} isDisabled={!!adminOnly} onPress={() => setConfirm(true)}>Reset</Button></Why>
        </SettingRow>
      </SettingsCard>
      <Dialog isOpen={confirm} onOpenChange={setConfirm} size="sm" title="Reset demo data?" description={`Every change on ${s.node} is deleted. This cannot be undone.`} footer={(close) => (
        <>
          <Button variant="ghost" onPress={close}>Cancel</Button>
          <Button variant="destructive" isDisabled={reset.isPending} onPress={() => reset.mutate()}>{reset.isPending ? "Resetting…" : "Reset everything"}</Button>
        </>
      )}>
        <p className="flex items-start gap-2 text-body text-muted-foreground"><WarningOctagonIcon size={18} className="mt-0.5 shrink-0 text-alert" />In a real deployment this action does not exist: records are never deleted, only archived.</p>
      </Dialog>
    </>
  );
}

function DepartmentRow({ d, adminOnly }: { d: Department; adminOnly?: string }) {
  const t = useT();
  const update = useUpdateDepartment();
  const [closing, setClosing] = useState(false);
  const [reopening, setReopening] = useState(false);
  const [reason, setReason] = useState("");
  const hint = d.closed ? t("settings.departmentClosed", { reason: d.closedReason, when: d.closedAt ? ago(d.closedAt) : "" }) : `${d.beds} beds · ${d.head}`;
  return (
    <SettingRow title={d.name} hint={hint}>
      <span className="flex items-center gap-2">
        {d.closed && <Chip tone="outline">{t("header.closed")}</Chip>}
        <Why reason={adminOnly}>
          {d.closed ? (
            <Button isDisabled={!!adminOnly} onPress={() => setReopening(true)}>{t("settings.reopen")}</Button>
          ) : (
            <Button isDisabled={!!adminOnly} onPress={() => setClosing(true)}>{t("settings.close")}</Button>
          )}
        </Why>
      </span>
      <Dialog isOpen={closing} onOpenChange={setClosing} size="sm" title={t("settings.closeTitle", { dept: d.name })} description={t("settings.closeHint")} footer={(close) => (
        <>
          <Button variant="ghost" onPress={close}>Cancel</Button>
          <Button
            variant="primary"
            isDisabled={!reason.trim() || update.isPending}
            onPress={() => update.mutate({ id: d.id, patch: { closed: true, closedReason: reason.trim() } }, { onSuccess: () => { setClosing(false); setReason(""); } })}
          >
            {t("settings.close")}
          </Button>
        </>
      )}>
        <TextField label={t("settings.closeReason")} value={reason} onChange={setReason} maxLength={200} autoFocus />
      </Dialog>
      <Dialog isOpen={reopening} onOpenChange={setReopening} size="sm" title={t("settings.reopenTitle", { dept: d.name })} description={t("settings.reopenHint")} footer={(close) => (
        <>
          <Button variant="ghost" onPress={close}>Cancel</Button>
          <Button variant="primary" isDisabled={update.isPending} onPress={() => update.mutate({ id: d.id, patch: { closed: false } }, { onSuccess: () => setReopening(false) })}>{t("settings.reopen")}</Button>
        </>
      )}>
        <p className="text-body text-muted-foreground">{t("settings.departmentClosed", { reason: d.closedReason, when: d.closedAt ? ago(d.closedAt) : "" })}</p>
      </Dialog>
    </SettingRow>
  );
}

export function SyncSettings() {
  const t = useT();
  const { data: s, isError, refetch } = useSettings();
  const { data: hospitals, isLoading, isError: peersError, refetch: refetchPeers } = useHospitals();
  const { data: me } = useMe();
  const update = useUpdateSettings();
  if (isError) return <ErrorState onRetry={() => refetch()} />;
  if (!s) return <Skeleton className="h-96 w-full rounded-card" />;
  const adminOnly = me?.admin ? undefined : t("settings.adminOnly");
  const peers = hospitals?.filter((h) => h.status !== "local");
  return (
    <>
      <SettingsCard title="Network and sync" description="Every change is saved here first, then sent to the hospitals that need it.">
        <SettingRow title="Share new resources by default" hint="Free beds and idle equipment are offered to the network as soon as they are added">
          <Why reason={adminOnly}><Switch aria-label="Share by default" isDisabled={!!adminOnly} isSelected={s.shareByDefault} onChange={(v) => update.mutate({ shareByDefault: v })} /></Why>
        </SettingRow>
        <SettingRow title="Simulate a network outage" hint="Cuts this node off: other hospitals show as offline. Local work continues.">
          <Why reason={adminOnly}>
            <Switch aria-label="Simulate a network outage" isDisabled={!!adminOnly} isSelected={s.offlineMode} onChange={(v) => update.mutate({ offlineMode: v }, { onSuccess: () => toast(v ? `${s.node} is offline` : `${s.node} is back online`, { description: v ? "Changes are queued and will sync when the link returns." : "Queued changes are syncing now." }) })} />
          </Why>
        </SettingRow>
      </SettingsCard>
      <SettingsCard title="Trusted nodes" description="Hospitals this node exchanges data with over mutual TLS.">
        {isLoading && <div className="p-6"><SkeletonLines lines={5} /></div>}
        {peersError && <ErrorState onRetry={() => refetchPeers()} />}
        {peers?.length === 0 && <EmptyState icon={ShareNetworkIcon} title={t("settings.peersEmpty")} description={t("settings.peersEmptyHint")} />}
        {peers?.map((h) => (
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
  const t = useT();
  const { data: sessions, isLoading, isError, refetch } = useSessions();
  const revoke = useRevokeSession();
  const [changing, setChanging] = useState(false);
  const current = sessions?.find((x) => x.current);
  return (
    <>
      <SettingsCard title="Sign-in" description="Access to patient records requires a second factor.">
        <SettingRow title="Two-factor authentication" hint="Authenticator app code. Security keys come in a later release.">
          {current && <Chip tone={current.secondFactor ? "green" : "outline"}>{current.secondFactor ? t("settings.factorDone") : t("settings.factorMissing")}</Chip>}
        </SettingRow>
        <SettingRow title="Password" hint="Changing it signs out your other sessions">
          <Button onPress={() => setChanging(true)}>Change password</Button>
        </SettingRow>
      </SettingsCard>
      <SettingsCard title="Active sessions" description="Signed-in devices on this node.">
        {isLoading && <div className="p-6"><SkeletonLines lines={3} /></div>}
        {isError && <ErrorState onRetry={() => refetch()} />}
        {sessions?.length === 0 && <EmptyState icon={DesktopIcon} title={t("settings.sessionsEmpty")} />}
        {sessions?.map((x) => (
          <div key={x.id} className="flex items-center gap-4 px-6 py-3.5">
            <span className="flex size-9 items-center justify-center rounded-control bg-subtle"><DesktopIcon size={18} /></span>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate text-body-strong">{x.userAgent || "Unknown device"}</span>
              <span className="text-meta text-faint-foreground">Signed in {ago(x.createdAt)} · last seen {ago(x.lastSeenAt)}</span>
            </span>
            {x.current ? <Chip tone="green">This device</Chip> : <Button size="sm" isDisabled={revoke.isPending} onPress={() => revoke.mutate(x.id)}>Sign out</Button>}
          </div>
        ))}
      </SettingsCard>
      <PasswordDialog isOpen={changing} onOpenChange={setChanging} />
    </>
  );
}

function PasswordDialog({ isOpen, onOpenChange }: { isOpen: boolean; onOpenChange: (o: boolean) => void }) {
  const change = useChangePassword();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const fields = isApiError(change.error, 422) ? change.error.fields ?? {} : {};
  const error = change.error && !isApiError(change.error, 422) ? (isApiError(change.error, 403) ? "The current password is wrong." : change.error.message) : null;
  const close = (o: boolean) => {
    onOpenChange(o);
    if (!o) {
      setCurrent("");
      setNext("");
      change.reset();
    }
  };
  return (
    <Dialog isOpen={isOpen} onOpenChange={close} size="sm" title="Change password" footer={(done) => (
      <>
        <Button variant="ghost" onPress={done}>Cancel</Button>
        <Button variant="primary" isDisabled={!current || !next || change.isPending} onPress={() => change.mutate({ current, next }, { onSuccess: () => close(false) })}>{change.isPending ? "Saving…" : "Change password"}</Button>
      </>
    )}>
      <div className="flex flex-col gap-4">
        <TextField label="Current password" type="password" autoComplete="current-password" value={current} onChange={setCurrent} autoFocus isInvalid={!!fields.current} errorMessage={fields.current} />
        <TextField label="New password" type="password" autoComplete="new-password" value={next} onChange={setNext} description="At least 12 characters." isInvalid={!!fields.next} errorMessage={fields.next} />
        {error && <p role="alert" className="text-meta text-alert">{error}</p>}
      </div>
    </Dialog>
  );
}

export function AuditSettings() {
  const t = useT();
  const { page = 1 } = route.useSearch();
  const navigate = route.useNavigate();
  const { data, isLoading, isError, error, refetch } = useAuditPage(page);
  const { data: verify } = useAuditVerify();
  if (isApiError(error, 403)) return <EmptyState icon={ClipboardTextIcon} title={t("settings.audit")} description={t("settings.adminOnly")} />;
  return (
    <SettingsCard
      title="Audit log"
      description="Every read and change of clinical data is recorded on the node and cannot be edited."
      action={
        <span className="flex items-center gap-2">
          {verify && <Chip tone={verify.valid ? "green" : "alert"}>{verify.valid ? t("settings.chainValid") : t("settings.chainBroken", { id: verify.brokenAt?.slice(0, 8) ?? "?" })}</Chip>}
          <Button icon={DownloadSimpleIcon} isDisabled={!data?.rows.length} onPress={() => { downloadCsv("saga-audit.csv", [["When", "Who", "Action", "Target", "Node"], ...(data?.rows ?? []).map((a) => [a.at, a.actor, a.action, a.target, a.node])]); toast.success("Audit page exported"); }}>Export</Button>
        </span>
      }
    >
      {isLoading && <div className="p-6"><SkeletonLines lines={8} /></div>}
      {isError && <ErrorState onRetry={() => refetch()} />}
      {data?.rows.length === 0 && <EmptyState icon={ClipboardTextIcon} title={t("settings.auditEmpty")} description={t("settings.auditEmptyHint")} />}
      {data?.rows.map((a) => (
        <div key={a.id} className="flex items-center gap-4 px-6 py-3">
          <Avatar name={a.actor} size="sm" />
          <span className="min-w-0 flex-1 truncate text-body"><span className="font-medium">{a.actor}</span> {a.action} <span className="text-muted-foreground">{a.target}</span></span>
          <span className="text-mono text-faint-foreground">{a.node}</span>
          <span className="w-24 text-right text-meta text-faint-foreground">{ago(a.at)}</span>
        </div>
      ))}
      {data && data.pageCount > 1 && (
        <div className="flex justify-end px-6 py-3">
          <Pagination page={page} pageCount={data.pageCount} onChange={(p) => navigate({ search: (s) => ({ ...s, page: p > 1 ? p : undefined }) })} />
        </div>
      )}
    </SettingsCard>
  );
}
