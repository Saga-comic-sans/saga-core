import { createFileRoute, redirect } from "@tanstack/react-router";
import { meQueryOptions } from "@/features/auth";
import { OnboardingPage, setupStatusOptions } from "@/features/onboarding";

export const Route = createFileRoute("/onboarding")({
  validateSearch: (s: Record<string, unknown>): { hospital?: string; city?: string } => ({
    ...(typeof s.hospital === "string" ? { hospital: s.hospital } : {}),
    ...(typeof s.city === "string" ? { city: s.city } : {}),
  }),
  beforeLoad: async ({ context }) => {
    const { needed } = await context.queryClient.fetchQuery(setupStatusOptions());
    if (needed) return { resume: false };
    const signedIn = await context.queryClient.ensureQueryData(meQueryOptions()).then(
      () => true,
      () => false,
    );
    if (!signedIn) throw redirect({ to: "/login", search: { registered: true } });
    return { resume: true };
  },
  component: Onboarding,
});

function Onboarding() {
  return <OnboardingPage resume={Route.useRouteContext().resume} prefill={Route.useSearch()} />;
}
