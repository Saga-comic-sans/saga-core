import { createFileRoute, redirect } from "@tanstack/react-router";
import { LoginPage, meQueryOptions } from "@/features/auth";
import { setupStatusOptions } from "@/features/onboarding";

export const Route = createFileRoute("/login")({
  validateSearch: (s: Record<string, unknown>): { next?: string; registered?: boolean } => ({
    ...(typeof s.next === "string" ? { next: s.next } : {}),
    ...(s.registered === true || s.registered === "true" ? { registered: true } : {}),
  }),
  beforeLoad: async ({ context }) => {
    const setup = await context.queryClient.fetchQuery(setupStatusOptions()).catch(() => ({ needed: false }));
    if (setup.needed) throw redirect({ to: "/onboarding" });
    const signedIn = await context.queryClient.ensureQueryData(meQueryOptions()).then(
      () => true,
      () => false,
    );
    if (signedIn) throw redirect({ to: "/patients" });
  },
  component: LoginPage,
});
