import type { BackupMeshEntry, BackupOverview } from "../types";

const byNode = (a: BackupMeshEntry, b: BackupMeshEntry) => a.node.localeCompare(b.node);

export const toBackupOverview = (wire: BackupOverview): BackupOverview => ({ ...wire, hospitals: [...wire.hospitals].sort(byNode) });

export const walTail = (segment?: string) => (segment ? segment.split(".")[0].slice(-8) : undefined);
