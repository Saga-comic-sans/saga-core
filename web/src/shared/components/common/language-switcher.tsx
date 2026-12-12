import { flushSync } from "react-dom";
import { Button as AriaButton, Menu as AriaMenu, MenuItem as AriaMenuItem, type Selection } from "react-aria-components";
import { CheckIcon, TranslateIcon } from "@phosphor-icons/react";
import { MenuTrigger, Popover, Tooltip } from "@/components/ui/overlays";
import { cx } from "@/lib/cx";
import { useLocale, useT, type Locale } from "@/i18n";

// Endonyms: each language is named in itself, so a reader who cannot read the current interface still finds theirs.
const LANGUAGES: { id: Locale; name: string }[] = [
  { id: "en", name: "English" },
  { id: "fr", name: "Français" },
  { id: "ar", name: "العربية" },
];

/** Switch language with a cross-fade (View Transitions where the browser has them, never under reduced motion). */
function switchTo(setLocale: (l: Locale) => void, next: Locale) {
  const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (reduce || !document.startViewTransition) return setLocale(next);
  document.startViewTransition(() => flushSync(() => setLocale(next)));
}

export interface LanguageSwitcherProps {
  /** `pill`: icon + code, for the landing nav. `rail`: a round code button, for the app nav rail. */
  variant?: "pill" | "rail";
  className?: string;
}

export function LanguageSwitcher({ variant = "pill", className }: LanguageSwitcherProps) {
  const t = useT();
  const { locale, setLocale } = useLocale();
  const current = LANGUAGES.find((l) => l.id === locale) ?? LANGUAGES[0];
  const isRail = variant === "rail";

  const onSelectionChange = (keys: Selection) => {
    const next = keys === "all" ? undefined : ([...keys][0] as Locale | undefined);
    if (next && next !== locale) switchTo(setLocale, next);
  };

  const trigger = (
    <AriaButton
      aria-label={`${t("language.label")}: ${current.name}`}
      className={cx(
        "group flex shrink-0 items-center justify-center text-foreground outline-none transition-colors duration-150 data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring",
        isRail
          ? "size-9 rounded-full hover:bg-foreground/5 md:size-10"
          : "h-9 gap-1.5 rounded-full ps-2.5 pe-3 hover:bg-subtle data-[pressed]:bg-subtle",
        className,
      )}
    >
      {isRail ? (
        <span className="font-mono text-[12px] font-medium uppercase leading-none tracking-wide">{current.id}</span>
      ) : (
        <>
          <TranslateIcon size={16} aria-hidden className="text-muted-foreground transition-transform duration-300 group-data-[pressed]:rotate-12" />
          <span className="font-mono text-[12px] font-medium uppercase leading-none">{current.id}</span>
        </>
      )}
    </AriaButton>
  );

  return (
    <MenuTrigger>
      {isRail ? (
        <Tooltip placement="end" content={t("language.label")}>
          {trigger}
        </Tooltip>
      ) : (
        trigger
      )}
      <Popover placement={isRail ? "end bottom" : "bottom end"} className="min-w-52">
        <p className="px-3.5 pb-1 pt-3 text-label text-faint-foreground">{t("language.label")}</p>
        <AriaMenu
          aria-label={t("language.label")}
          selectionMode="single"
          disallowEmptySelection
          selectedKeys={[locale]}
          onSelectionChange={onSelectionChange}
          className="p-1 outline-none"
        >
          {LANGUAGES.map((l) => (
            <AriaMenuItem
              key={l.id}
              id={l.id}
              textValue={l.name}
              className="group flex cursor-default items-center gap-3 rounded-[7px] px-2.5 py-2 outline-none data-[focused]:bg-subtle"
            >
              <span aria-hidden className="flex size-7 shrink-0 items-center justify-center rounded-full border border-border font-mono text-[11px] font-medium uppercase text-muted-foreground group-data-[selected]:border-transparent group-data-[selected]:bg-primary group-data-[selected]:text-primary-foreground">
                {l.id}
              </span>
              <span lang={l.id} className="flex-1 text-body">
                {l.name}
              </span>
              <CheckIcon size={14} weight="bold" aria-hidden className="invisible text-foreground group-data-[selected]:visible" />
            </AriaMenuItem>
          ))}
        </AriaMenu>
      </Popover>
    </MenuTrigger>
  );
}
