import { commit, db, logAudit } from "@/mocks/db";
import { answer, titleFor } from "@/mocks/assistant-engine";
import type { AssistantThread, DepartmentId } from "@/mocks/types";
import { NotFoundError, respond } from "./util";

export function listThreads(): Promise<AssistantThread[]> {
  return respond(() => [...db.threads].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt)));
}

export function getThread(id: string): Promise<AssistantThread> {
  return respond(() => {
    const t = db.threads.find((x) => x.id === id);
    if (!t) throw new NotFoundError("This conversation");
    return t;
  });
}

/** Ask a question in a thread (a new one when threadId is missing). Returns the thread with the answer appended. */
export function ask(question: string, opts: { threadId?: string; patientId?: string; dept: DepartmentId }): Promise<AssistantThread> {
  return respond(
    () => {
      const now = new Date().toISOString();
      let t = opts.threadId ? db.threads.find((x) => x.id === opts.threadId) : undefined;
      if (!t) {
        t = { id: `th-${Date.now().toString(36)}`, title: titleFor(question), createdAt: now, updatedAt: now, patientId: opts.patientId, messages: [] };
        db.threads.unshift(t);
      }
      const a = answer(db, question, { dept: opts.dept, patientId: t.patientId ?? opts.patientId });
      t.messages.push({ id: `m-${Date.now()}-u`, role: "user", text: question, at: now }, { id: `m-${Date.now()}-a`, role: "assistant", text: a.text, at: new Date().toISOString(), sources: a.sources });
      t.updatedAt = now;
      if (a.sources.some((s) => s.kind === "patient")) logAudit("asked the assistant about", a.sources.filter((s) => s.kind === "patient").map((s) => s.label).join(", "));
      commit();
      return t;
    },
    700,
    1300,
  );
}

export function renameThread(id: string, title: string): Promise<void> {
  return respond(() => {
    const t = db.threads.find((x) => x.id === id);
    if (t) t.title = title.trim() || t.title;
    commit();
  });
}

export function deleteThread(id: string): Promise<void> {
  return respond(() => {
    db.threads = db.threads.filter((x) => x.id !== id);
    commit();
  });
}
