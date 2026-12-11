import { Outlet, createFileRoute, redirect } from "@tanstack/react-router";
import { AppShell } from "@/components/shell/app-shell";
import { isUnauthenticated, meQueryOptions } from "@/features/auth";

export const Route = createFileRoute("/_app")({
  beforeLoad: async ({ context, location }) => {
    try {
      await context.queryClient.ensureQueryData(meQueryOptions());
    } catch (e) {
      if (isUnauthenticated(e)) throw redirect({ to: "/login", search: { next: location.href } });
      throw e;
    }
  },
  component: () => (
    <AppShell>
      <Outlet />
    </AppShell>
  ),
});
