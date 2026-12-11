import { createFileRoute } from "@tanstack/react-router";
import { SETTINGS_TABS, SettingsPage, settingsQueryOptions, type SettingsSearch, type SettingsTab } from "@/features/settings";

export const Route = createFileRoute("/_app/settings")({
  // A bad URL falls back to the defaults instead of erroring.
  validateSearch: (s: Record<string, unknown>): SettingsSearch => {
    const tab = SETTINGS_TABS.includes(s.tab as SettingsTab) ? (s.tab as SettingsTab) : undefined;
    const page = Number(s.page);
    return { ...(tab && { tab }), ...(Number.isInteger(page) && page > 1 && { page }) };
  },
  loader: ({ context }) => context.queryClient.ensureQueryData(settingsQueryOptions()),
  component: SettingsPage,
});
