import { createFileRoute, redirect } from "@tanstack/react-router";
import { LoginPage, meQueryOptions } from "@/features/auth";

export const Route = createFileRoute("/login")({
  validateSearch: (s: Record<string, unknown>): { next?: string } => (typeof s.next === "string" ? { next: s.next } : {}),
  beforeLoad: async ({ context }) => {
    const signedIn = await context.queryClient.ensureQueryData(meQueryOptions()).then(
      () => true,
      () => false,
    );
    if (signedIn) throw redirect({ to: "/patients" });
  },
  component: LoginPage,
});
