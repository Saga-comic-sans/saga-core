import { createFileRoute } from "@tanstack/react-router";
import { JoinPage } from "@/features/auth";

export const Route = createFileRoute("/join")({ component: JoinPage });
