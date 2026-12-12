import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { RouterProvider, createRouter } from "@tanstack/react-router";
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { routeTree } from "./routeTree.gen";
import { PageLoader } from "@/components/brand/loader";
import { RouteError } from "@/shared/components/common/route-error";
import { applyTheme, useTheme } from "@/stores/ui";
import { applyLocale, useLocale } from "@/i18n";
import { isApiError, isSecondFactorRequired } from "@/shared/api/errors";
import { useSecondFactorStore } from "@/shared/stores/second-factor-store";
import "./styles.css";

const askSecondFactor = (e: unknown) => {
  if (isSecondFactorRequired(e)) useSecondFactorStore.getState().setRequired(true);
};

const queryClient = new QueryClient({
  queryCache: new QueryCache({ onError: askSecondFactor }),
  mutationCache: new MutationCache({ onError: askSecondFactor }),
  defaultOptions: { queries: { staleTime: 20_000, retry: (n, e) => n < 1 && !(isApiError(e) && e.status < 500), refetchOnWindowFocus: false } },
});

const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: "intent",
  defaultPendingComponent: () => <PageLoader />,
  defaultErrorComponent: RouteError, // a crash in one page keeps the shell and every other page working
  defaultPendingMs: 150,
  scrollRestoration: true,
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

applyTheme(useTheme.getState().theme);
useTheme.subscribe((s) => applyTheme(s.theme));
applyLocale(useLocale.getState().locale);
useLocale.subscribe((s) => applyLocale(s.locale));

createRoot(document.getElementById("app")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
