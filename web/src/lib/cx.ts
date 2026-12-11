import { clsx, type ClassValue } from "clsx";
import { extendTailwindMerge } from "tailwind-merge";

// Teach tailwind-merge the composite type utilities so `cx("text-body", "text-meta")` keeps the last one.
const merge = extendTailwindMerge({
  extend: {
    classGroups: {
      "font-size": [
        "text-metric", "text-page-title", "text-section", "text-body", "text-body-strong",
        "text-meta", "text-chip", "text-micro", "text-mono", "text-label", "text-display",
      ],
    },
  },
});

export function cx(...inputs: ClassValue[]) {
  return merge(clsx(inputs));
}
