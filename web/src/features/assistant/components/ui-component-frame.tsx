import { useEffect, useMemo, useRef, useState } from "react";
import { useDarkMode } from "../hooks/use-dark-mode";
import { parseFrameMessage, withTheme } from "../lib/frame-protocol";
import type { FormSubmission, UiComponent } from "../types";

const MIN_HEIGHT = 80;
const MAX_HEIGHT = 1400;

/**
 * Shows one UI component of an answer. Every type renders the same way, so a new component type on
 * the node needs no change here. The HTML runs in a sandboxed iframe with scripts only: no same
 * origin (no cookies, no access to this page), no forms, no popups, no network (the document's CSP).
 * It talks to the page only through postMessage: resize and form submissions.
 */
export function UiComponentFrame({ component, onSubmit }: { component: UiComponent; onSubmit?: (s: FormSubmission) => void }) {
  const frame = useRef<HTMLIFrameElement>(null);
  const [height, setHeight] = useState(240);
  const dark = useDarkMode();
  const srcDoc = useMemo(() => withTheme(component.html, dark), [component.html, dark]);

  // Subscribing to window messages is a browser event, not data fetching.
  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      if (!frame.current || e.source !== frame.current.contentWindow) return;
      const msg = parseFrameMessage(e.data);
      if (!msg || msg.component !== component.id) return;
      if (msg.type === "saga:resize") setHeight(Math.min(Math.max(Math.ceil(msg.height), MIN_HEIGHT), MAX_HEIGHT));
      else onSubmit?.({ component, form: msg.form, values: msg.values });
    };
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, [component, onSubmit]);

  return (
    <iframe
      ref={frame}
      title={component.title}
      srcDoc={srcDoc}
      sandbox="allow-scripts"
      referrerPolicy="no-referrer"
      loading="lazy"
      data-component-type={component.type}
      className="block w-full border-0 bg-transparent"
      style={{ height }}
    />
  );
}
