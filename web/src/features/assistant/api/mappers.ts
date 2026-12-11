import type { ChatMessage, Thread, ThreadWire } from "../types";

// Schema type -> UI type: optional arrays become empty arrays.
export const toThread = (wire: ThreadWire): Thread => ({
  id: wire.id,
  title: wire.title,
  createdAt: wire.createdAt,
  updatedAt: wire.updatedAt,
  patientId: wire.patientId,
  messages: wire.messages.map(
    (m): ChatMessage => ({ id: m.id, role: m.role, text: m.text, at: m.at, sources: m.sources ?? [], components: m.components ?? [] }),
  ),
});

export const toThreads = (wire: ThreadWire[]): Thread[] => wire.map(toThread);
