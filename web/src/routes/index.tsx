import { createFileRoute } from "@tanstack/react-router";
import { useMe } from "@/features/auth";
import { LandingPage } from "@/features/landing";

export const Route = createFileRoute("/")({ component: Landing });

function Landing() {
  return <LandingPage isSignedIn={!!useMe().data} />;
}
