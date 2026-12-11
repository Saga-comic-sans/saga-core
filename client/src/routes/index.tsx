import { createFileRoute } from "@tanstack/react-router";
import { LogoAnimation, MarkSpinner } from "@/components/brand/loader";

export const Route = createFileRoute("/")({
  component: () => (
    <main className="grid min-h-dvh place-items-center bg-muted">
      <div className="flex flex-col items-center gap-12">
        <LogoAnimation width={320} />
        <MarkSpinner size={40} />
      </div>
    </main>
  ),
});
