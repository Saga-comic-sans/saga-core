import { useEffect, useState } from "react";
import { Outlet, createRootRouteWithContext, Link, type ErrorComponentProps } from "@tanstack/react-router";
import type { QueryClient } from "@tanstack/react-query";
import { CompassIcon, WarningOctagonIcon } from "@phosphor-icons/react";
import { SplashScreen } from "@/components/brand/loader";
import { Toaster } from "@/components/ui/feedback";
import { Button } from "@/components/ui/button";

const BOOT_KEY = "saga.booted";

function Root() {
  // The node "boots" once per session: the Figma logo animation plays through to the full logo.
  const [booting, setBooting] = useState(() => {
    try {
      return sessionStorage.getItem(BOOT_KEY) !== "1";
    } catch {
      return false;
    }
  });
  useEffect(() => {
    if (!booting) return;
    const id = setTimeout(() => {
      setBooting(false);
      try {
        sessionStorage.setItem(BOOT_KEY, "1");
      } catch {
        /* ignore */
      }
    }, 2600);
    return () => clearTimeout(id);
  }, [booting]);
  return (
    <>
      {booting ? <SplashScreen /> : <Outlet />}
      <Toaster />
    </>
  );
}

function NotFound() {
  return (
    <main className="grid min-h-dvh place-items-center px-6">
      <div className="flex max-w-sm flex-col items-center gap-4 text-center">
        <span className="flex size-12 items-center justify-center rounded-full bg-subtle"><CompassIcon size={22} /></span>
        <h1 className="text-page-title">This page is not on node-03</h1>
        <p className="text-body text-muted-foreground">The link may be old, or the page lives on another hospital's node.</p>
        <Link to="/patients"><Button variant="primary">Back to patients</Button></Link>
      </div>
    </main>
  );
}

function RootError({ error, reset }: ErrorComponentProps) {
  return (
    <main className="grid min-h-dvh place-items-center px-6">
      <div className="flex max-w-md flex-col items-center gap-4 text-center">
        <span className="flex size-12 items-center justify-center rounded-full bg-alert-soft text-alert"><WarningOctagonIcon size={22} /></span>
        <h1 className="text-page-title">Something went wrong</h1>
        <p className="text-body text-muted-foreground">Nothing was lost: every change is saved on this node first. {error instanceof Error ? error.message : ""}</p>
        <Button variant="primary" onPress={reset}>Try again</Button>
      </div>
    </main>
  );
}

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: Root,
  notFoundComponent: NotFound,
  errorComponent: RootError,
});
