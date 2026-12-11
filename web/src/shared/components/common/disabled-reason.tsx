import type { ReactElement } from "react";

/**
 * Explains why a control is disabled. A disabled react-aria button gets no hover or focus, so the
 * reason sits on a wrapper (native title) instead of a Tooltip.
 */
export function DisabledReason({ reason, children }: { reason?: string; children: ReactElement }) {
  return reason ? <span title={reason} className="inline-flex">{children}</span> : children;
}
