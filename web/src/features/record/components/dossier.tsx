import { useEffect, useRef, useState } from "react";
import { EditorContent, useEditor, useEditorState } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import { TableKit } from "@tiptap/extension-table";
import Placeholder from "@tiptap/extension-placeholder";
import { Button as AriaButton } from "react-aria-components";
import { toast } from "sonner";
import { CloudCheckIcon, ListBulletsIcon, LockSimpleIcon, PaperclipIcon, TextBIcon, TextHThreeIcon, TextItalicIcon, WarningCircleIcon, type Icon } from "@phosphor-icons/react";
import { LogoMark } from "@/components/brand/logo";
import { SegmentedControl } from "@/components/ui/tabs";
import { Select } from "@/components/ui/fields";
import { Spinner } from "@/components/ui/feedback";
import { Tooltip } from "@/components/ui/overlays";
import { ago, day } from "@/lib/format";
import { deptName } from "@/lib/departments";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { ageOf, fullName } from "@/shared/lib/patient";
import { usePatient } from "../api/queries";
import { useSaveRecord } from "../api/mutations";
import type { Patient, Staff } from "../types";
import { Vitals } from "./vitals";
import { Medications } from "./medications";
import { Timeline } from "./timeline";
import { FilesPanel } from "./files-panel";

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
/** onTyping is called on every keystroke, so the presence heartbeat can say "editing". */
export function Dossier({ patient, attending, onTyping }: { patient: Patient; attending?: Staff; onTyping?: () => void }) {
  const t = useT();
  const [view, setView] = useState("dossier");
  const save = useSaveRecord(patient.id);
  const { refetch } = usePatient(patient.id);
  // The live version this editor's text builds on; sent as baseVersion, moved by every own save.
  const base = useRef(patient.recordVersion);
  const [isConflict, setConflict] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const isSaving = useRef(false);

  // One save at a time, so each one builds on the version the previous one created.
  const flush = (e: { getHTML: () => string }) => {
    if (isSaving.current) {
      timer.current = setTimeout(() => flush(e), 400);
      return;
    }
    isSaving.current = true;
    save
      .mutateAsync({ html: e.getHTML(), baseVersion: base.current })
      .then(
        (r) => {
          base.current = r.version;
        },
        (err: unknown) => {
          if (isApiError(err, 409)) setConflict(true);
        },
      )
      .finally(() => {
        isSaving.current = false;
      });
  };

  const editor = useEditor({
    extensions: [StarterKit.configure({ heading: { levels: [3] } }), TableKit.configure({ table: { resizable: false } }), Placeholder.configure({ placeholder: "Write the clinical note…" })],
    content: patient.recordHtml,
    editable: !patient.recordSigned,
    editorProps: { attributes: { class: "record-doc", "aria-label": "Medical record" } },
    // Only real edits save: TipTap also emits update for setEditable and similar calls.
    onUpdate: ({ editor: e, transaction }) => {
      if (!transaction.docChanged) return;
      onTyping?.();
      clearTimeout(timer.current);
      timer.current = setTimeout(() => flush(e), 1200);
    },
  });
  useEffect(() => () => clearTimeout(timer.current), []);

  // A newer live version from elsewhere (a restore, another user's save after a reload) replaces the
  // text; signing locks the editor. Own saves already moved `base`, so they do not reset the cursor.
  useEffect(() => {
    if (!editor) return;
    editor.setEditable(!patient.recordSigned && !isConflict, false);
    if (patient.recordVersion > base.current) {
      base.current = patient.recordVersion;
      editor.commands.setContent(patient.recordHtml, { emitUpdate: false });
    }
  }, [editor, patient.recordVersion, patient.recordHtml, patient.recordSigned, isConflict]);

  const reload = async () => {
    clearTimeout(timer.current);
    const { data } = await refetch();
    if (!data || !editor) return;
    base.current = data.recordVersion;
    editor.commands.setContent(data.recordHtml, { emitUpdate: false });
    setConflict(false);
  };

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
            {save.isPending ? <Spinner size={14} /> : patient.recordSigned ? <LockSimpleIcon size={16} /> : <CloudCheckIcon size={16} className="text-primary" />}
            {save.isPending
              ? t("record.saving")
              : patient.recordSigned
                ? t("record.signedLocked")
                : t("record.savedSynced", { ago: ago(save.data?.savedAt ?? patient.recordSavedAt) })}
          </span>
          <Select aria-label="Version" className="w-36" selectedKey={patient.versions[0]?.id} options={patient.versions.map((v) => ({ id: v.id, label: v.label }))} onSelectionChange={(k) => k !== patient.versions[0]?.id && toast("Viewing an older version is read-only", { description: "Open Versions in the side panel to restore it." })} />
        </div>
      </div>

      {isConflict ? (
        <div role="alert" className="no-print flex flex-wrap items-center gap-3 border-b border-separator bg-alert-soft px-4 py-2.5">
          <WarningCircleIcon size={16} weight="bold" className="shrink-0 text-alert" />
          <span className="flex-1 text-body">{t("record.conflict")}</span>
          <AriaButton onPress={reload} className="rounded-control px-2.5 py-1 text-body-strong outline-none data-[hovered]:bg-subtle data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring">
            {t("record.reload")}
          </AriaButton>
        </div>
      ) : null}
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
            <Vitals patientId={patient.id} vitals={patient.vitals} canEdit={!isConflict} />
            <Medications patientId={patient.id} medications={patient.medications} canEdit={!isConflict} />
          </article>
        )}
        {view === "timeline" && <Timeline events={patient.events} />}
        {view === "files" && <FilesPanel patientId={patient.id} />}
      </div>
    </section>
  );
}
