import type { components } from "@/shared/api/schema.gen";

type S = components["schemas"];
export type ThreadWire = S["AssistantThread"];
export type AskInput = S["AskRequest"];
export type AssistantSource = S["AssistantSource"];
/** One UI component of an answer: a self-contained HTML document rendered by the node. */
export type UiComponent = S["AssistantComponent"];

export interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  text: string;
  at: string;
  sources: AssistantSource[];
  components: UiComponent[];
}

export interface Thread {
  id: string;
  title: string;
  createdAt: string;
  updatedAt: string;
  patientId?: string;
  messages: ChatMessage[];
}

/** Search params of /assistant (the command palette links here with ?q=). */
export type AssistantSearch = { thread?: string; patient?: string; q?: string };

/** What a form component sent back through postMessage. */
export interface FormSubmission {
  component: UiComponent;
  form: string;
  values: Record<string, string>;
}
