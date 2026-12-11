import { forwardRef, type ReactNode } from "react";
import { Button as AriaButton, type ButtonProps as AriaButtonProps } from "react-aria-components";
import type { Icon } from "@phosphor-icons/react";
import { cx } from "@/lib/cx";

export type ButtonVariant = "primary" | "outline" | "ghost" | "secondary" | "destructive";
export type ButtonSize = "sm" | "md";

const base =
  "relative inline-flex shrink-0 cursor-default select-none items-center justify-center whitespace-nowrap outline-none transition-[background-color,box-shadow,transform,color] duration-150 " +
  "data-[pressed]:scale-[0.98] data-[disabled]:cursor-not-allowed data-[disabled]:opacity-45 " +
  "data-[focus-visible]:outline-2 data-[focus-visible]:outline-offset-2 data-[focus-visible]:outline-ring";

const variants: Record<ButtonVariant, string> = {
  // One green: hover lifts with a shadow instead of introducing a darker green.
  primary: "bg-primary text-primary-foreground data-[hovered]:shadow-island",
  outline: "border border-border bg-card text-foreground shadow-field data-[hovered]:bg-muted",
  ghost: "text-foreground data-[hovered]:bg-subtle",
  secondary: "bg-subtle text-foreground data-[hovered]:bg-border",
  destructive: "bg-destructive text-destructive-foreground data-[hovered]:shadow-island",
};

const sizes: Record<ButtonSize, string> = {
  sm: "h-8 gap-1.5 rounded-control px-3 text-chip",
  md: "h-9 gap-2 rounded-control px-3.5 text-body-strong",
};

export interface ButtonProps extends Omit<AriaButtonProps, "children" | "className"> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  icon?: Icon;
  iconRight?: Icon;
  className?: string;
  children?: ReactNode;
}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = "outline", size = "md", icon: IconLeft, iconRight: IconRight, className, children, ...props },
  ref,
) {
  const iconSize = size === "sm" ? 14 : 16;
  return (
    <AriaButton ref={ref} {...props} className={cx(base, variants[variant], sizes[size], className)}>
      {IconLeft && <IconLeft size={iconSize} weight={variant === "primary" ? "bold" : "regular"} aria-hidden />}
      {children}
      {IconRight && <IconRight size={iconSize} aria-hidden />}
    </AriaButton>
  );
});

export interface IconButtonProps extends Omit<AriaButtonProps, "children" | "className"> {
  icon: Icon;
  "aria-label": string;
  variant?: "ghost" | "outline" | "glass";
  size?: "sm" | "md";
  className?: string;
  iconClassName?: string;
}

export const IconButton = forwardRef<HTMLButtonElement, IconButtonProps>(function IconButton(
  { icon: I, variant = "ghost", size = "md", className, iconClassName, ...props },
  ref,
) {
  const v = {
    ghost: "text-foreground data-[hovered]:bg-subtle",
    outline: "border border-border bg-card shadow-field text-foreground data-[hovered]:bg-muted",
    glass: "text-foreground data-[hovered]:bg-[var(--glass-highlight)]",
  }[variant];
  return (
    <AriaButton
      ref={ref}
      {...props}
      className={cx(base, v, size === "sm" ? "size-8 rounded-control" : "size-9 rounded-control", className)}
    >
      <I size={size === "sm" ? 16 : 18} className={iconClassName} aria-hidden />
    </AriaButton>
  );
});
