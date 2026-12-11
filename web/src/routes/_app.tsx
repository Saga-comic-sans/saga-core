import { Outlet, createFileRoute, redirect } from "@tanstack/react-router";
import { isSignedIn } from "@/api/auth";
import { AppShell } from "@/components/shell/app-shell";

export const Route = createFileRoute("/_app")({
  beforeLoad: ({ location }) => {
    if (!isSignedIn()) throw redirect({ to: "/login", search: { next: location.href } });
  },
  component: () => (
    <AppShell>
      <Outlet />
    </AppShell>
  ),
});
