import { createFileRoute, redirect } from "@tanstack/react-router";
import { isSignedIn } from "@/api/auth";

export const Route = createFileRoute("/")({
  beforeLoad: () => {
    throw redirect({ to: isSignedIn() ? "/patients" : "/login" });
  },
});
