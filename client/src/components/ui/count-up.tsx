import { useEffect, useState } from "react";

/**
 * Counts the leading number of a value up from zero on mount ("1,284", "78%", "6 / 18", "4.6 days").
 * Text around the number is kept; reduced motion shows the final value at once.
 */
export function CountUp({ value, ms = 900 }: { value: string | number; ms?: number }) {
  const text = String(value);
  const m = text.match(/^(\D*)([\d,]*\.?\d+)(.*)$/s);
  const target = m ? Number(m[2].replace(/,/g, "")) : 0;
  const decimals = m?.[2].includes(".") ? m[2].split(".")[1].length : 0;
  const [n, setN] = useState(() => (typeof window !== "undefined" && window.matchMedia("(prefers-reduced-motion: reduce)").matches ? target : 0));
  useEffect(() => {
    if (!m || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return setN(target);
    let raf = 0;
    const t0 = performance.now();
    const tick = (t: number) => {
      const k = Math.min(1, (t - t0) / ms);
      setN(target * (1 - Math.pow(1 - k, 4)));
      if (k < 1) raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target, ms]);
  if (!m) return <>{text}</>;
  const shown = n.toLocaleString("en-US", { minimumFractionDigits: decimals, maximumFractionDigits: decimals, useGrouping: m[2].includes(",") });
  return (
    <>
      <span className="sr-only">{text}</span>
      <span aria-hidden>{m[1]}{shown}{m[3]}</span>
    </>
  );
}
