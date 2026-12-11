import { cx } from "@/lib/cx";

const sizes = { xs: "size-5 text-[9px]", sm: "size-6 text-micro", md: "size-8 text-chip", lg: "size-10 text-body-strong", xl: "size-14 text-section" } as const;

export function initials(name: string) {
  const parts = name.replace(/^Dr\.?\s+/i, "").split(/\s+/).filter(Boolean);
  return ((parts[0]?.[0] ?? "") + (parts.length > 1 ? parts[parts.length - 1][0] : "")).toUpperCase();
}

/** Initials avatar. `solid` is the green version (Ink initials); default sits on --subtle. */
export function Avatar({
  name,
  size = "sm",
  solid,
  ring,
  className,
}: {
  name: string;
  size?: keyof typeof sizes;
  solid?: boolean;
  ring?: boolean;
  className?: string;
}) {
  return (
    <span
      title={name}
      className={cx(
        "inline-flex shrink-0 select-none items-center justify-center rounded-full font-medium",
        solid ? "bg-primary text-primary-foreground" : "bg-subtle text-foreground",
        ring && "ring-2 ring-card",
        sizes[size],
        className,
      )}
    >
      {initials(name)}
    </span>
  );
}

export function AvatarStack({ names, size = "sm", max = 3 }: { names: string[]; size?: keyof typeof sizes; max?: number }) {
  const shown = names.slice(0, max);
  const rest = names.length - shown.length;
  return (
    <span className="inline-flex items-center">
      {shown.map((n, i) => (
        <Avatar key={n} name={n} size={size} ring solid={i === 0} className={i ? "-ml-1.5" : undefined} />
      ))}
      {rest > 0 && <span className="-ml-1.5 inline-flex size-6 items-center justify-center rounded-full bg-subtle text-micro ring-2 ring-card">+{rest}</span>}
    </span>
  );
}
