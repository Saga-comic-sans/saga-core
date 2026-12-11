export const MAX_FILE_BYTES = 20 * 1024 * 1024;

export const fileUrl = (id: string): string => `/api/v1/files/${encodeURIComponent(id)}`;

export function fileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
