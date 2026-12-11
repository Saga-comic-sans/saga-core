import { useEffect, useRef, useState } from "react";
import { EditorContent, useEditor, useEditorState } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import { TableKit } from "@tiptap/extension-table";
import Placeholder from "@tiptap/extension-placeholder";
import { Button as AriaButton } from "react-aria-components";
import { toast } from "sonner";
import {
  CloudCheckIcon,
  FilePdfIcon,
  ImageIcon,
  ListBulletsIcon,
  PaperclipIcon,
  TextBIcon,
  TextHThreeIcon,
  TextItalicIcon,
  WarningCircleIcon,
  type Icon,
} from "@phosphor-icons/react";
import { LogoMark } from "@/components/brand/logo";
import { SegmentedControl } from "@/components/ui/tabs";
import { Select } from "@/components/ui/fields";
import { Spinner } from "@/components/ui/feedback";
import { Tooltip } from "@/components/ui/overlays";
import { useSaveRecord } from "@/hooks/queries";
import { ago, day } from "@/lib/format";
import { deptName } from "@/lib/departments";
import { ageOf, fullName } from "@/api/patients";
import { cx } from "@/lib/cx";
import type { Patient, Staff } from "@/mocks/types";
import { RemotePresence } from "./presence";
import { Vitals } from "./vitals";
import { Timeline } from "./timeline";

function ToolButton({ icon: I, label, active, onPress }: { icon: Icon; label: string; active?: boolean; onPress: () => void }) {
  return (
    <Tooltip content={label}>
      <AriaButton aria-label={label} aria-pressed={active} onPress={onPress} className={cx("flex size-8 items-center justify-center rounded-control text-muted-foreground outline-none data-[hovered]:bg-subtle data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring", active && "bg-subtle text-foreground")}>
        <I size={16} weight={active ? "bold" : "regular"} />
      </AriaButton>
    </Tooltip>
  );
}

/** The live medical record (Figma: Patient record › Dossier). Autosaves to the node. */
export function Dossier({ patient, attending }: { patient: Patient; attending?: Staff }) {
  const [view, setView] = useState("dossier");
  const save = useSaveRecord(patient.id);
  const [savedAt, setSavedAt] = useState(patient.versions[0]?.at ?? patient.updatedAt);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  const editor = useEditor({
    extensions: [StarterKit.configure({ heading: { levels: [3] } }), TableKit.configure({ table: { resizable: false } }), Placeholder.configure({ placeholder: "Write the clinical note…" }), RemotePresence],
    content: patient.recordHtml,
    editorProps: { attributes: { class: "record-doc", "aria-label": "Medical record" } },
    onUpdate: ({ editor: e }) => {
      clearTimeout(timer.current);
      timer.current = setTimeout(() => save.mutate(e.getHTML(), { onSuccess: (r) => setSavedAt(r.savedAt) }), 1200);
    },
  });
  useEffect(() => () => clearTimeout(timer.current), []);

  const state = useEditorState({
    editor,
    selector: ({ editor: e }) => ({ bold: e?.isActive("bold") ?? false, italic: e?.isActive("italic") ?? false, list: e?.isActive("bulletList") ?? false, h: e?.isActive("heading") ?? false }),
  });

  const [, tick] = useState(0);
  useEffect(() => {
    const id = setInterval(() => tick((n) => n + 1), 15_000);
    return () => clearInterval(id);
  }, []);

  return (
    <section className="flex min-w-0 flex-1 flex-col overflow-hidden rounded-card border border-border bg-card" aria-label="Medical record">
      <div className="no-print flex items-center justify-between gap-3 border-b border-separator px-3 py-2.5">
        <SegmentedControl aria-label="Record view" value={view} onChange={setView} items={[{ id: "dossier", label: "Dossier" }, { id: "timeline", label: "Timeline" }, { id: "files", label: "Files" }]} />
        <div className="flex items-center gap-1">
          {view === "dossier" && editor && (
            <>
              <ToolButton icon={TextHThreeIcon} label="Section title" active={state?.h} onPress={() => editor.chain().focus().toggleHeading({ level: 3 }).run()} />
              <ToolButton icon={TextBIcon} label="Bold (Ctrl B)" active={state?.bold} onPress={() => editor.chain().focus().toggleBold().run()} />
              <ToolButton icon={TextItalicIcon} label="Italic (Ctrl I)" active={state?.italic} onPress={() => editor.chain().focus().toggleItalic().run()} />
              <ToolButton icon={ListBulletsIcon} label="Bulleted list" active={state?.list} onPress={() => editor.chain().focus().toggleBulletList().run()} />
              <ToolButton icon={PaperclipIcon} label="Attach a file" onPress={() => setView("files")} />
              <span className="mx-1.5 h-5 w-px bg-border" aria-hidden />
            </>
          )}
          <span className="flex items-center gap-1.5 px-1.5 text-meta text-muted-foreground" aria-live="polite">
            {save.isPending ? <Spinner size={14} /> : <CloudCheckIcon size={16} className="text-primary" />}
            {save.isPending ? "Saving on node-03…" : `Saved on this node · synced ${ago(savedAt)}`}
          </span>
          <Select aria-label="Version" className="w-36" selectedKey={patient.versions[0]?.id} options={patient.versions.map((v) => ({ id: v.id, label: v.label }))} onSelectionChange={(k) => k !== patient.versions[0]?.id && toast("Viewing an older version is read-only", { description: "Open Versions in the side panel to restore it." })} />
        </div>
      </div>

      <div className="flex-1 overflow-y-auto bg-muted px-6 pt-6">
        {view === "dossier" && (
          <article className="mx-auto mb-6 flex max-w-[780px] flex-col gap-5 rounded-panel border border-border bg-card px-5 py-6 shadow-island animate-fade-up sm:px-10 sm:py-8">
            <div className="flex items-center justify-between">
              <span className="flex items-center gap-2 text-label text-faint-foreground">
                <LogoMark size={16} className="text-foreground" /> Medical record · {deptName(patient.departmentId)}
              </span>
              <span className="text-mono text-faint-foreground">MRN {patient.mrn}</span>
            </div>
            <h2 className="text-[24px] font-semibold leading-8">{fullName(patient)}</h2>
            <dl className="grid grid-cols-2 gap-4 rounded-[8px] sm:grid-cols-4 border border-border bg-muted px-4 py-3.5">
              {[
                ["Date of birth", `${day(patient.dob)} · ${ageOf(patient.dob)} y`],
                ["Blood type", patient.bloodType],
                ["Attending", attending?.name ?? "—"],
                ["Admitted", `${day(patient.admittedAt)}${patient.bed ? ` · Bed ${patient.bed}` : ""}`],
              ].map(([k, v]) => (
                <div key={k} className="flex flex-col gap-1">
                  <dt className="text-micro uppercase tracking-wide text-faint-foreground">{k}</dt>
                  <dd className="text-body-strong">{v}</dd>
                </div>
              ))}
            </dl>
            {patient.allergies.map((a) => (
              <div key={a} role="alert" className="flex items-start gap-3 rounded-[8px] bg-alert-soft px-4 py-3">
                <WarningCircleIcon size={18} weight="bold" className="mt-0.5 shrink-0 text-alert" />
                <div className="flex flex-col">
                  <span className="text-body-strong text-alert">Allergy: {a}</span>
                  <span className="text-meta text-muted-foreground">Do not prescribe {a.toLowerCase()}-class drugs. Confirmed on admission.</span>
                </div>
              </div>
            ))}
            <EditorContent editor={editor} />
            {patient.vitals.length > 0 && <Vitals vitals={patient.vitals} />}
          </article>
        )}
        {view === "timeline" && <Timeline events={patient.events} />}
        {view === "files" && (
          <ul className="mx-auto mb-6 grid max-w-[780px] grid-cols-2 gap-3 animate-fade-up">
            {[
              [FilePdfIcon, "ECG 12-lead · 10 Dec 08:12.pdf", "412 KB · from the cardiology cart"],
              [ImageIcon, "Coronary angiography · LAD.dcm", "48 MB · PACS link, stays on node-03"],
              [FilePdfIcon, "Discharge letter draft.pdf", "96 KB · not signed"],
              [FilePdfIcon, "Lab report · troponin.pdf", "88 KB · Biochemistry"],
            ].map(([I, n, m]) => {
              const Ic = I as Icon;
              return (
                <li key={n as string} className="flex items-center gap-3 rounded-panel border border-border bg-card p-3.5">
                  <span className="flex size-10 items-center justify-center rounded-[8px] bg-subtle"><Ic size={20} /></span>
                  <span className="flex min-w-0 flex-col"><span className="truncate text-body-strong">{n as string}</span><span className="truncate text-meta text-faint-foreground">{m as string}</span></span>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </section>
  );
}
