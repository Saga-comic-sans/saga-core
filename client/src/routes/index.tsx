import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/")({
  component: () => (
    <main className="grid min-h-dvh place-items-center">
      <div className="flex flex-col items-center gap-2">
        <span className="text-page-title">SAGA</span>
        <span className="text-meta text-faint-foreground">Distributed hospital management</span>
      </div>
    </main>
  ),
});
