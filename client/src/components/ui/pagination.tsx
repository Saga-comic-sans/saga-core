import { CaretLeftIcon, CaretRightIcon } from "@phosphor-icons/react";
import { Button as AriaButton } from "react-aria-components";
import { cx } from "@/lib/cx";

function pages(current: number, total: number): (number | "…")[] {
  if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1);
  const out: (number | "…")[] = [1];
  const a = Math.max(2, current - 1);
  const b = Math.min(total - 1, current + 1);
  if (a > 2) out.push("…");
  for (let i = a; i <= b; i++) out.push(i);
  if (b < total - 1) out.push("…");
  out.push(total);
  return out;
}

const btn = "flex h-8 min-w-8 items-center justify-center gap-1 rounded-control px-2 text-body text-muted-foreground outline-none data-[hovered]:bg-subtle data-[disabled]:opacity-40 data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring";

/** Numbered pagination with ellipsis collapsing (Board UI pagination). */
export function Pagination({ page, pageCount, onChange }: { page: number; pageCount: number; onChange: (p: number) => void }) {
  return (
    <nav aria-label="Pagination" className="flex items-center gap-1">
      <AriaButton className={btn} isDisabled={page <= 1} onPress={() => onChange(page - 1)}>
        <CaretLeftIcon size={14} /> Previous
      </AriaButton>
      {pages(page, Math.max(1, pageCount)).map((p, i) =>
        p === "…" ? (
          <span key={`e${i}`} className="px-1 text-faint-foreground">…</span>
        ) : (
          <AriaButton key={p} aria-current={p === page ? "page" : undefined} onPress={() => onChange(p)} className={cx(btn, p === page && "border border-border bg-muted font-medium text-foreground")}>
            {p}
          </AriaButton>
        ),
      )}
      <AriaButton className={btn} isDisabled={page >= pageCount} onPress={() => onChange(page + 1)}>
        Next <CaretRightIcon size={14} />
      </AriaButton>
    </nav>
  );
}
