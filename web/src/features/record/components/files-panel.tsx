import { FileTrigger } from "react-aria-components";
import { toast } from "sonner";
import { FileIcon, FilePdfIcon, ImageIcon, PaperclipIcon, type Icon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { ago } from "@/lib/format";
import { useT } from "@/i18n";
import { usePatientFiles } from "../api/queries";
import { useUploadFile } from "../api/mutations";
import { MAX_FILE_BYTES, fileSize, fileUrl } from "../lib/files";

const iconOf = (mime: string): Icon => (mime === "application/pdf" ? FilePdfIcon : mime.startsWith("image/") ? ImageIcon : FileIcon);

/** Files tab of the record: list, attach (multipart, ≤ 20 MiB), download. */
export function FilesPanel({ patientId }: { patientId: string }) {
  const t = useT();
  const files = usePatientFiles(patientId);
  const upload = useUploadFile(patientId);

  const attach = (list: FileList | null) => {
    const file = list?.[0];
    if (!file) return;
    if (file.size > MAX_FILE_BYTES) {
      toast.error(t("record.files.tooBig"), { description: file.name });
      return;
    }
    upload.mutate(file);
  };

  return (
    <div className="mx-auto mb-6 flex max-w-[780px] flex-col gap-3 animate-fade-up">
      <div className="flex items-center justify-between">
        <span className="text-meta text-faint-foreground">{t("record.files.hint")}</span>
        <FileTrigger onSelect={attach}>
          <Button icon={PaperclipIcon} isDisabled={upload.isPending}>{upload.isPending ? t("record.files.uploading") : t("record.files.attach")}</Button>
        </FileTrigger>
      </div>
      {files.isLoading && (
        <ul className="grid grid-cols-2 gap-3">
          {Array.from({ length: 4 }, (_, i) => (
            <li key={i} className="flex items-center gap-3 rounded-panel border border-border bg-card p-3.5">
              <Skeleton className="size-10" />
              <span className="flex flex-col gap-2"><Skeleton className="h-3 w-40" /><Skeleton className="h-2.5 w-24" /></span>
            </li>
          ))}
        </ul>
      )}
      {files.isError && <ErrorState className="rounded-panel border border-border bg-card" onRetry={() => files.refetch()} />}
      {files.data?.length === 0 && <EmptyState className="rounded-panel border border-border bg-card" icon={PaperclipIcon} title={t("record.files.empty")} description={t("record.files.emptyHint")} />}
      {files.data && files.data.length > 0 && (
        <ul className="grid grid-cols-2 gap-3">
          {files.data.map((f) => {
            const I = iconOf(f.mime);
            return (
              <li key={f.id}>
                <a
                  href={fileUrl(f.id)}
                  download={f.name}
                  className="flex items-center gap-3 rounded-panel border border-border bg-card p-3.5 outline-none hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
                >
                  <span className="flex size-10 shrink-0 items-center justify-center rounded-[8px] bg-subtle"><I size={20} /></span>
                  <span className="flex min-w-0 flex-col">
                    <span className="truncate text-body-strong">{f.name}</span>
                    <span className="truncate text-meta text-faint-foreground">{fileSize(f.size)} · {ago(f.uploadedAt)}</span>
                  </span>
                </a>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
