import { Fragment, useEffect, useState, type ReactNode } from "react";

/** Render the assistant's tiny markdown subset: paragraphs, "- " bullets and **bold**. */
export function RichText({ text }: { text: string }) {
  const blocks: ReactNode[] = [];
  let list: string[] = [];
  const flush = () => {
    if (list.length) blocks.push(<ul key={`u${blocks.length}`} className="flex list-disc flex-col gap-1 pl-5 marker:text-faint-foreground">{list.map((l, i) => <li key={i}>{inline(l)}</li>)}</ul>);
    list = [];
  };
  for (const line of text.split("\n")) {
    if (line.startsWith("- ")) list.push(line.slice(2));
    else {
      flush();
      if (line.trim()) blocks.push(<p key={`p${blocks.length}`}>{inline(line)}</p>);
    }
  }
  flush();
  return <div className="flex flex-col gap-2.5 text-body leading-6">{blocks}</div>;
}

function inline(s: string) {
  return s.split(/(\*\*[^*]+\*\*)/g).map((part, i) => (part.startsWith("**") ? <strong key={i} className="font-semibold">{part.slice(2, -2)}</strong> : <Fragment key={i}>{part}</Fragment>));
}

/** Reveal text progressively, like a streamed answer. Shows everything at once under reduced motion. */
export function useTypewriter(text: string, active: boolean, onDone?: () => void) {
  const [n, setN] = useState(active ? 0 : text.length);
  useEffect(() => {
    if (!active || window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      setN(text.length);
      if (active) onDone?.();
      return;
    }
    setN(0);
    const id = setInterval(() => {
      setN((x) => {
        const next = Math.min(text.length, x + 3 + Math.floor(Math.random() * 4));
        if (next >= text.length) {
          clearInterval(id);
          onDone?.();
        }
        return next;
      });
    }, 16);
    return () => clearInterval(id);
    // onDone is a fresh closure each render; restarting on it would loop.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [text, active]);
  return text.slice(0, n);
}
