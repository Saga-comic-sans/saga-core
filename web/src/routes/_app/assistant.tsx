import { useEffect, useRef, useState } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { toast } from "sonner";
import { ArrowUpIcon, ChatCircleDotsIcon, CopyIcon, DropIcon, FirstAidKitIcon, HospitalIcon, NotePencilIcon, PaperPlaneTiltIcon, TrashIcon, UserIcon, XIcon, type Icon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button, IconButton } from "@/components/ui/button";
import { Chip } from "@/components/ui/badges";
import { SkeletonLines } from "@/components/ui/feedback";
import { LogoMark } from "@/components/brand/logo";
import { MarkSpinner } from "@/components/brand/loader";
import { RichText, useTypewriter } from "@/components/assistant/message";
import { useAsk, useDeleteThread, useThread, useThreads } from "@/hooks/queries";
import { usePatient } from "@/features/record";
import { useDepartment } from "@/stores/ui";
import { fullName } from "@/shared/lib/patient";
import { ago } from "@/lib/format";
import { cx } from "@/lib/cx";
import type { AssistantMessage, AssistantSource } from "@/mocks/types";

type Search = { thread?: string; patient?: string; q?: string };

export const Route = createFileRoute("/_app/assistant")({
  validateSearch: (s: Record<string, unknown>): Search => ({
    ...(typeof s.thread === "string" && { thread: s.thread }),
    ...(typeof s.patient === "string" && { patient: s.patient }),
    ...(typeof s.q === "string" && { q: s.q }),
  }),
  component: AssistantPage,
});

const PANEL = "flex min-h-0 flex-col rounded-card border border-border bg-card shadow-island";

const GENERAL = ["How many free beds do we have?", "Is our O− stock low?", "Which patients are critical?", "Which hospitals are offline?"];
const ABOUT_PATIENT = ["Summarise this patient", "Any allergies?", "Current medications", "Latest vitals"];

/** SAGA Assistant (ports the old AI chat): conversations · chat · sources. */
function AssistantPage() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const dept = useDepartment((s) => s.dept);
  const threads = useThreads();
  const thread = useThread(search.thread);
  const ask = useAsk();
  const del = useDeleteThread();
  const [draft, setDraft] = useState("");
  const [pendingQ, setPendingQ] = useState<string | null>(null);
  const [typingId, setTypingId] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const initial = useRef(false);

  const patientId = thread.data?.patientId ?? search.patient;
  const patient = usePatient(patientId ?? "");
  const messages = thread.data?.messages ?? [];
  const lastAnswer = [...messages].reverse().find((m) => m.role === "assistant");
  const selected = messages.find((m) => m.id === selectedId) ?? lastAnswer;
  const patientName = patient.data ? fullName(patient.data) : undefined;

  const send = (text: string) => {
    const question = text.trim();
    if (!question || ask.isPending) return;
    setDraft("");
    setPendingQ(question);
    ask.mutate(
      { question, threadId: search.thread, patientId, dept },
      {
        onSuccess: (t) => {
          const last = t.messages[t.messages.length - 1];
          setTypingId(last.id);
          setSelectedId(last.id);
          if (t.id !== search.thread) navigate({ search: { thread: t.id, patient: t.patientId }, replace: true });
        },
        onSettled: () => setPendingQ(null),
      },
    );
  };

  useEffect(() => {
    if (search.q && !initial.current) {
      initial.current = true;
      send(search.q);
    }
    // Only on arrival with ?q= (from the command palette).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    scroller.current?.scrollTo({ top: scroller.current.scrollHeight, behavior: "smooth" });
  }, [messages.length, pendingQ]);

  const newChat = () => {
    setSelectedId(null);
    setTypingId(null);
    navigate({ search: {} });
  };

  return (
    <>
      <PageHeader title={<PageTitle k="nav.assistant" />} />
      <div className="grid h-[calc(100dvh-200px)] min-h-[520px] grid-cols-1 gap-4 md:h-[calc(100dvh-140px)] lg:grid-cols-[240px_1fr] xl:grid-cols-[256px_1fr_300px]">
        <aside className={cx(PANEL, "hidden lg:flex")} aria-label="Conversations">
          <div className="p-3">
            <Button icon={NotePencilIcon} className="w-full" onPress={newChat}>New conversation</Button>
          </div>
          <div className="flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto px-2 pb-3">
            <span className="px-2.5 pb-1 pt-1 text-label text-faint-foreground">Recent</span>
            {threads.isLoading && <div className="px-2.5"><SkeletonLines lines={5} /></div>}
            {threads.data?.length === 0 && <p className="px-2.5 text-meta text-faint-foreground">Your conversations stay on node-03.</p>}
            {threads.data?.map((t) => {
              const on = t.id === search.thread;
              return (
                <div key={t.id} className={cx("group flex items-center gap-1 rounded-[12px] pr-1", on ? "bg-subtle" : "hover:bg-muted")}>
                  <Link to="/assistant" search={{ thread: t.id }} onClick={() => { setTypingId(null); setSelectedId(null); }} className="flex min-w-0 flex-1 flex-col gap-0.5 rounded-[12px] px-2.5 py-2 outline-none focus-visible:outline-2 focus-visible:outline-ring" aria-current={on ? "page" : undefined}>
                    <span className={cx("truncate text-body", on && "font-medium")}>{t.title}</span>
                    <span className="text-micro text-faint-foreground">{ago(t.updatedAt)}{t.patientId && " · patient"}</span>
                  </Link>
                  <IconButton icon={TrashIcon} size="sm" aria-label={`Delete ${t.title}`} className="opacity-0 group-hover:opacity-100 data-[focus-visible]:opacity-100" onPress={() => del.mutate(t.id, { onSuccess: () => { if (on) newChat(); toast("Conversation deleted"); } })} />
                </div>
              );
            })}
          </div>
        </aside>

        <section className={PANEL} aria-label="Chat">
          <header className="flex h-14 shrink-0 items-center justify-between gap-3 border-b border-separator px-5">
            <h2 className="truncate text-body-strong">{thread.data?.title ?? "New conversation"}</h2>
            {patientId && (
              <Chip tone="outline" icon={<UserIcon size={12} />}>
                About {patientName ?? "a patient"}
                {!thread.data && (
                  <Link to="/assistant" search={{}} aria-label="Remove patient context" className="-mr-1 ml-0.5 rounded-full p-0.5 hover:bg-subtle"><XIcon size={12} /></Link>
                )}
              </Chip>
            )}
          </header>

          <div ref={scroller} className="flex min-h-0 flex-1 flex-col overflow-y-auto">
            <div className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-6 px-6 py-6">
              {thread.isLoading && <SkeletonLines lines={6} />}
              {!search.thread && !pendingQ && (
                <div className="flex flex-1 flex-col items-center justify-center gap-5 text-center animate-fade-up">
                  <LogoMark size={44} className="text-foreground" />
                  <div className="flex flex-col gap-1">
                    <h3 className="text-section">{patientName ? `Ask about ${patientName}` : "Ask about your hospital"}</h3>
                    <p className="max-w-md text-body text-muted-foreground">Answers come from the patients, resources and requests on node-03, with the rows they used. Nothing leaves the hospital.</p>
                  </div>
                  <div className="flex max-w-lg flex-wrap justify-center gap-2">
                    {(patientId ? ABOUT_PATIENT : GENERAL).map((s) => (
                      <button key={s} type="button" onClick={() => send(s)} className="rounded-full border border-border bg-card px-3.5 py-1.5 text-body shadow-field outline-none transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring">{s}</button>
                    ))}
                  </div>
                </div>
              )}
              {messages.map((m) => (
                <Message key={m.id} m={m} typing={m.id === typingId} onTyped={() => setTypingId(null)} selected={m.id === selected?.id} onSelect={() => setSelectedId(m.id)} />
              ))}
              {pendingQ && (
                <>
                  <UserBubble text={pendingQ} />
                  <div className="flex items-center gap-3 text-meta text-muted-foreground" role="status">
                    <MarkSpinner size={22} label="Thinking" />
                    Searching node-03…
                  </div>
                </>
              )}
            </div>
          </div>

          <form
            className="shrink-0 p-4 pt-0"
            onSubmit={(e) => {
              e.preventDefault();
              send(draft);
            }}
          >
            <div className="mx-auto flex max-w-2xl items-end gap-2 rounded-[22px] border border-border bg-card p-2 pl-4 shadow-field focus-within:border-faint-foreground">
              <textarea
                aria-label="Message"
                rows={1}
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                    e.preventDefault();
                    send(draft);
                  }
                }}
                placeholder={patientName ? `Ask about ${patientName}…` : "Ask about patients, beds, blood or the network…"}
                className="field-sizing-content max-h-40 min-h-9 flex-1 resize-none bg-transparent py-1.5 text-body outline-none focus-visible:outline-none placeholder:text-faint-foreground"
              />
              <IconButton type="submit" icon={ask.isPending ? PaperPlaneTiltIcon : ArrowUpIcon} aria-label="Send" isDisabled={!draft.trim() || ask.isPending} className="rounded-full bg-primary text-primary-foreground data-[hovered]:bg-primary data-[disabled]:opacity-40" />
            </div>
            <p className="mt-2 text-center text-micro text-faint-foreground">Enter to send · Shift+Enter for a new line · Check answers before acting on them clinically.</p>
          </form>
        </section>

        <aside className={cx(PANEL, "hidden xl:flex")} aria-label="Sources">
          <header className="flex h-14 shrink-0 items-center border-b border-separator px-5">
            <h2 className="text-body-strong">Sources</h2>
            {!!selected?.sources?.length && <span className="ml-2 text-meta text-faint-foreground">{selected.sources.length}</span>}
          </header>
          <div className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto p-2">
            {!selected?.sources?.length ? (
              <p className="px-3 py-3 text-meta text-faint-foreground">The records, resources and hospitals an answer used show up here.</p>
            ) : (
              selected.sources.map((s) => <SourceRow key={`${s.kind}-${s.id}`} s={s} />)
            )}
          </div>
        </aside>
      </div>
    </>
  );
}

function UserBubble({ text }: { text: string }) {
  return <div className="ml-auto max-w-[80%] whitespace-pre-wrap rounded-[20px] rounded-br-md bg-subtle px-4 py-2.5 text-body">{text}</div>;
}

function Message({ m, typing, onTyped, selected, onSelect }: { m: AssistantMessage; typing: boolean; onTyped: () => void; selected: boolean; onSelect: () => void }) {
  const shown = useTypewriter(m.text, typing, onTyped);
  if (m.role === "user") return <UserBubble text={m.text} />;
  return (
    <div className="flex gap-3">
      <LogoMark size={24} className="mt-0.5 text-foreground" title="Assistant" />
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <div aria-live={typing ? "polite" : undefined}>
          <RichText text={shown} />
          {typing && <span className="ml-0.5 inline-block h-4 w-1.5 animate-caret rounded-sm bg-primary align-middle" aria-hidden />}
        </div>
        {!typing && (
          <div className="flex items-center gap-1">
            <IconButton icon={CopyIcon} size="sm" aria-label="Copy answer" onPress={() => navigator.clipboard.writeText(m.text.replace(/\*\*/g, "")).then(() => toast.success("Answer copied"))} />
            {!!m.sources?.length && (
              <button type="button" onClick={onSelect} className={cx("rounded-full px-2.5 py-1 text-chip outline-none focus-visible:outline-2 focus-visible:outline-ring", selected ? "bg-subtle text-foreground" : "text-muted-foreground hover:bg-muted")}>
                {m.sources.length} source{m.sources.length > 1 ? "s" : ""}
              </button>
            )}
          </div>
        )}
      </div>
    </div>
  );
}

const SOURCE_ICON: Record<AssistantSource["kind"], Icon> = { patient: UserIcon, resource: FirstAidKitIcon, hospital: HospitalIcon, request: ChatCircleDotsIcon };

function SourceRow({ s }: { s: AssistantSource }) {
  const I = s.label.includes("cells") || s.label.includes("Platelets") || s.label.includes("plasma") ? DropIcon : SOURCE_ICON[s.kind];
  const inner = (
    <>
      <span className="flex size-8 shrink-0 items-center justify-center rounded-[10px] bg-subtle"><I size={16} /></span>
      <span className="flex min-w-0 flex-col">
        <span className="truncate text-body-strong">{s.label}</span>
        <span className="truncate text-meta text-faint-foreground">{s.sub}</span>
      </span>
    </>
  );
  const cls = "flex items-center gap-3 rounded-[14px] px-3 py-2.5 outline-none transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring";
  if (s.kind === "patient") return <Link to="/patients/$id" params={{ id: s.id }} className={cls}>{inner}</Link>;
  if (s.kind === "hospital") return <Link to="/network" search={{ h: s.id }} className={cls}>{inner}</Link>;
  if (s.kind === "request") return <Link to="/workflows" search={{ tab: "incoming" }} className={cls}>{inner}</Link>;
  return <Link to="/resources" className={cls}>{inner}</Link>;
}
