import { cx } from "@/lib/cx";

/** A miniature of the app in one theme, for the appearance picker. Fixed colours: it previews a theme, not the current one. */
export function ThemeSwatch({ theme }: { theme: "light" | "dark" | "system" }) {
  const dark = theme === "dark";
  return (
    <span className={cx("flex h-28 gap-2 overflow-hidden rounded-[12px] border border-border p-2.5", dark ? "bg-[#16181F]" : theme === "system" ? "bg-[linear-gradient(90deg,#fff_50%,#16181F_50%)]" : "bg-white")}>
      <span className={cx("w-6 rounded-full", dark ? "bg-[#23252D]" : "bg-[#F3F4F4]")} />
      <span className="flex flex-1 flex-col gap-2">
        <span className={cx("h-2.5 w-1/2 rounded", dark ? "bg-[#F8F8F8]" : "bg-[#16181F]")} />
        <span className={cx("flex-1 rounded-[8px] border", dark ? "border-[#2F3032] bg-[#1E2028]" : "border-[#E4E4E4] bg-white")} />
        <span className="h-3 w-10 rounded bg-[#00D084]" />
      </span>
    </span>
  );
}
