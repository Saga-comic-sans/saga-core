import { createFileRoute } from "@tanstack/react-router";
import { RegisterPage } from "@/features/onboarding";

export const Route = createFileRoute("/register")({ component: RegisterPage });
