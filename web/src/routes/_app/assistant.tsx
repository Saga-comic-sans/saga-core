import { createFileRoute } from "@tanstack/react-router";
import { AssistantPage, assistantThreadOptions, assistantThreadsOptions, type AssistantSearch } from "@/features/assistant";

export const Route = createFileRoute("/_app/assistant")({
  // A bad URL falls back to a new conversation instead of erroring.
  validateSearch: (s: Record<string, unknown>): AssistantSearch => ({
    ...(typeof s.thread === "string" && { thread: s.thread }),
    ...(typeof s.patient === "string" && { patient: s.patient }),
    ...(typeof s.q === "string" && { q: s.q }),
  }),
  loaderDeps: ({ search }) => ({ thread: search.thread }),
  loader: ({ context, deps }) =>
    Promise.all([
      context.queryClient.ensureQueryData(assistantThreadsOptions()),
      deps.thread ? context.queryClient.ensureQueryData(assistantThreadOptions(deps.thread)) : undefined,
    ]).catch(() => undefined), // the page shows the error with a retry
  component: AssistantPage,
});
