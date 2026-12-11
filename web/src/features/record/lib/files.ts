/** The node refuses bigger uploads (FR-REC files, ≤ 20 MiB). */
export const MAX_FILE_BYTES = 20 * 1024 * 1024;

/** Downloads are plain links: the browser streams the file and the node audits the read. */
export const fileUrl = (id: string): string => `/api/v1/files/${encodeURIComponent(id)}`;

export function fileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
