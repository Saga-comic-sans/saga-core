import type { ReactNode } from "react";
import { Tab, TabList, Tabs as AriaTabs, type Key, ToggleButton, ToggleButtonGroup } from "react-aria-components";
import { cx } from "@/lib/cx";
import { Count } from "./badges";

export interface TabItem {
  id: string;
  label: ReactNode;
  count?: number | string;
}

/** Underline tabs with count pills. Selected count turns green with Ink text. */
export function Tabs({
  items,
  selectedKey,
  onSelectionChange,
  className,
  "aria-label": ariaLabel,
}: {
  items: TabItem[];
  selectedKey: string;
  onSelectionChange: (key: string) => void;
  className?: string;
  "aria-label": string;
}) {
  return (
    <AriaTabs selectedKey={selectedKey} onSelectionChange={(k: Key) => onSelectionChange(String(k))} className={className}>
      <TabList aria-label={ariaLabel} className="flex gap-1">
        {items.map((t) => (
          <Tab
            key={t.id}
            id={t.id}
            className="group relative flex cursor-default items-center gap-1.5 px-2.5 pb-2.5 pt-1.5 text-body text-muted-foreground outline-none transition-colors data-[hovered]:text-foreground data-[selected]:text-foreground data-[selected]:font-medium data-[focus-visible]:rounded-control data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring"
          >
            {({ isSelected }) => (
              <>
                {t.label}
                {t.count !== undefined && <Count active={isSelected}>{t.count}</Count>}
                <span className={cx("absolute inset-x-1.5 -bottom-px h-0.5 rounded-full transition-colors", isSelected ? "bg-primary" : "bg-transparent")} />
              </>
            )}
          </Tab>
        ))}
      </TabList>
    </AriaTabs>
  );
}

/** Snow track with a white thumb (Board UI segmented control). */
export function SegmentedControl({
  items,
  value,
  onChange,
  className,
  size = "md",
  "aria-label": ariaLabel,
}: {
  items: { id: string; label: ReactNode }[];
  value: string;
  onChange: (id: string) => void;
  className?: string;
  size?: "sm" | "md";
  "aria-label": string;
}) {
  return (
    <ToggleButtonGroup
      aria-label={ariaLabel}
      selectionMode="single"
      disallowEmptySelection
      selectedKeys={[value]}
      onSelectionChange={(keys) => {
        const k = [...keys][0];
        if (k !== undefined) onChange(String(k));
      }}
      className={cx("inline-flex rounded-[9px] bg-subtle p-0.5", className)}
    >
      {items.map((i) => (
        <ToggleButton
          key={i.id}
          id={i.id}
          className={cx(
            "flex flex-1 cursor-default items-center justify-center gap-1.5 whitespace-nowrap rounded-[7px] px-3 text-chip text-muted-foreground outline-none transition-[background-color,color,box-shadow] duration-150",
            size === "sm" ? "h-7" : "h-8",
            "data-[hovered]:text-foreground data-[selected]:bg-card data-[selected]:text-foreground data-[selected]:shadow-field data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring",
          )}
        >
          {i.label}
        </ToggleButton>
      ))}
    </ToggleButtonGroup>
  );
}
