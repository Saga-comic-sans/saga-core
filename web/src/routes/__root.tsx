import { useEffect, useState } from "react";
import { Outlet, createRootRouteWithContext, Link, type ErrorComponentProps } from "@tanstack/react-router";
import type { QueryClient } from "@tanstack/react-query";
import { WarningOctagonIcon } from "@phosphor-icons/react";
import { LogoMark } from "@/components/brand/logo";
import { SplashScreen } from "@/components/brand/loader";
import { useNodeIdentity } from "@/features/health";
import { Toaster } from "@/components/ui/feedback";
import { Button } from "@/components/ui/button";

const BOOT_KEY = "saga.booted";

function Root() {
  const { node } = useNodeIdentity();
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
      }
    }, 2600);
    return () => clearTimeout(id);
  }, [booting]);
  return (
    <>
      {booting ? <SplashScreen node={node} /> : <Outlet />}
      <Toaster />
    </>
  );
}

function NotFound() {
  const { node } = useNodeIdentity();
  return (
    <main className="grid min-h-dvh place-items-center bg-background px-6">
      <div className="flex max-w-sm flex-col items-center gap-5 text-center animate-fade-up">
        <LogoMark size={40} className="text-foreground" />
        <div className="flex flex-col gap-2">
          <span className="text-label text-faint-foreground">404 · not found</span>
          <h1 className="text-page-title">This page is not on {node}</h1>
          <p className="text-body text-muted-foreground">The link may be old, or the page lives on another hospital's node.</p>
        </div>
        <div className="flex gap-2">
          <Button onPress={() => history.back()}>Go back</Button>
          <Link to="/patients" className="flex h-9 items-center rounded-control bg-primary px-3.5 text-body-strong text-primary-foreground outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">Open patients</Link>
        </div>
      </div>
    </main>
  );
}

function RootError({ error, reset }: ErrorComponentProps) {
  return (
    <main className="grid min-h-dvh place-items-center bg-background px-6">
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
