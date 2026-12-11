import type { ReactElement } from "react";

export function DisabledReason({ reason, children }: { reason?: string; children: ReactElement }) {
  return reason ? <span title={reason} className="inline-flex">{children}</span> : children;
}
