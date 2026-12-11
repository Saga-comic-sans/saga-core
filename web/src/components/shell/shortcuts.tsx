import { useEffect } from "react";
import { create } from "zustand";
import { Dialog } from "@/components/ui/overlays";
import { Kbd } from "@/components/ui/badges";

export const useShortcuts = create<{ open: boolean; setOpen: (o: boolean) => void }>((set) => ({ open: false, setOpen: (open) => set({ open }) }));

const GROUPS: { title: string; rows: [string, string[]][] }[] = [
  {
    title: "Everywhere",
    rows: [
      ["Search and commands", ["⌘", "K"]],
      ["Keyboard shortcuts", ["?"]],
      ["Close a dialog or menu", ["Esc"]],
    ],
  },
  {
    title: "Go to",
    rows: [
      ["Patients", ["G", "P"]],
      ["Resources", ["G", "R"]],
      ["Analytics", ["G", "A"]],
      ["Network", ["G", "N"]],
      ["Surveillance", ["G", "O"]],
      ["Workflows", ["G", "W"]],
      ["Assistant", ["G", "I"]],
      ["Settings", ["G", "S"]],
    ],
  },
  {
    title: "Editing",
    rows: [
      ["Save the workflow draft", ["⌘", "S"]],
      ["Bold in a record", ["⌘", "B"]],
      ["Italic in a record", ["⌘", "I"]],
      ["Send to the assistant", ["Enter"]],
      ["New line in the assistant", ["Shift", "Enter"]],
    ],
  },
];

/** "?" opens the shortcuts sheet, ignored while typing. */
export function useShortcutsKey() {
  const setOpen = useShortcuts((s) => s.setOpen);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement;
      if (e.key !== "?" || e.metaKey || e.ctrlKey || t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName)) return;
      e.preventDefault();
      setOpen(true);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [setOpen]);
}

export function ShortcutsDialog() {
  const { open, setOpen } = useShortcuts();
  const mac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);
  return (
    <Dialog isOpen={open} onOpenChange={setOpen} title="Keyboard shortcuts" description="Everything in SAGA works from the keyboard." size="lg">
      <div className="grid grid-cols-2 gap-x-8 gap-y-6">
        {GROUPS.map((g) => (
          <section key={g.title} className="flex flex-col gap-1">
            <h3 className="pb-1 text-label text-faint-foreground">{g.title}</h3>
            {g.rows.map(([label, keys]) => (
              <div key={label} className="flex items-center justify-between gap-4 py-1.5 text-body">
                <span>{label}</span>
                <span className="flex items-center gap-1">
                  {keys.map((k, i) => (
                    <Kbd key={i}>{k === "⌘" && !mac ? "Ctrl" : k}</Kbd>
                  ))}
                </span>
              </div>
            ))}
          </section>
        ))}
      </div>
    </Dialog>
  );
}
