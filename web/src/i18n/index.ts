import { create } from "zustand";
import { persist } from "zustand/middleware";
import { en } from "./en";
import { fr } from "./fr";
import { ar } from "./ar";

/**
 * Interface language (ports the old client's en/fr/ar). Clinical content such as
 * records and diagnoses stays in the language it was written in.
 */
export type Locale = "en" | "fr" | "ar";
export type MessageKey = keyof typeof en;

const DICTS: Record<Locale, Partial<Record<MessageKey, string>>> = { en, fr, ar };

export const useLocale = create<{ locale: Locale; setLocale: (l: Locale) => void }>()(
  persist((set) => ({ locale: "en", setLocale: (locale) => set({ locale }) }), { name: "saga.locale" }),
);

export function applyLocale(l: Locale) {
  document.documentElement.lang = l;
  document.documentElement.dir = l === "ar" ? "rtl" : "ltr";
}

/** Look a key up in the current language, falling back to English. `{name}` placeholders are filled from vars. */
export function translate(locale: Locale, key: MessageKey, vars?: Record<string, string | number>) {
  const s = DICTS[locale][key] ?? en[key];
  return vars ? s.replace(/\{(\w+)\}/g, (_, k: string) => String(vars[k] ?? `{${k}}`)) : s;
}

export function useT() {
  const locale = useLocale((s) => s.locale);
  return (key: MessageKey, vars?: Record<string, string | number>) => translate(locale, key, vars);
}
