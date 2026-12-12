import { Link, type LinkProps } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { cx } from "@/lib/cx";

// TanStack links styled with the Button recipe (components/ui/button.tsx): links navigate, buttons act.
const base =
  "inline-flex shrink-0 select-none items-center justify-center gap-2 whitespace-nowrap rounded-control text-body-strong outline-none " +
  "transition-[background-color,box-shadow,transform] duration-150 ease-out active:scale-[0.98] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";

const variants = {
  primary: "bg-primary text-primary-foreground hover:shadow-island",
  outline: "border border-border bg-card text-foreground shadow-field hover:bg-muted",
  ghost: "text-foreground hover:bg-subtle",
} as const;

const sizes = { md: "h-9 px-3.5", lg: "h-11 px-5" } as const;

export interface CtaLinkProps {
  to: LinkProps["to"];
  variant?: keyof typeof variants;
  size?: keyof typeof sizes;
  className?: string;
  children: ReactNode;
}

export function CtaLink({ to, variant = "primary", size = "md", className, children }: CtaLinkProps) {
  return (
    <Link to={to} className={cx(base, variants[variant], sizes[size], className)}>
      {children}
    </Link>
  );
}

export function CtaAnchor({ href, variant = "outline", size = "md", className, children }: Omit<CtaLinkProps, "to"> & { href: string }) {
  return (
    <a href={href} className={cx(base, variants[variant], sizes[size], className)}>
      {children}
    </a>
  );
}
