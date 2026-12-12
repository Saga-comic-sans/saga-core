export const backupsKeys = {
  all: ["backups"] as const,
  overview: () => [...backupsKeys.all, "overview"] as const,
};
