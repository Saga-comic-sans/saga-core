import { useSyncExternalStore } from "react";

const isDark = () => document.documentElement.classList.contains("dark");

function subscribe(onChange: () => void) {
  const observer = new MutationObserver(onChange);
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
  return () => observer.disconnect();
}

/** Whether the app is in dark mode (the theme store toggles .dark on <html>). */
export const useDarkMode = () => useSyncExternalStore(subscribe, isDark, () => false);
