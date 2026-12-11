import { Dialog, DialogTrigger } from "react-aria-components";
import { SlidersHorizontalIcon, TrashIcon } from "@phosphor-icons/react";
import { Button, IconButton } from "@/components/ui/button";
import { Switch } from "@/components/ui/fields";
import { Popover } from "@/components/ui/overlays";
import { useColumns, useRemoveColumn, useUpdateColumn } from "@/hooks/queries";
import { useDepartment } from "@/stores/ui";
import { TYPE_ICON } from "./patients-table";

/** Show, hide or remove columns. Built-in clinical columns can be hidden but not removed. */
export function ColumnsMenu() {
  const { dept } = useDepartment();
  const { data: columns } = useColumns(dept);
  const update = useUpdateColumn(dept);
  const remove = useRemoveColumn(dept);
  return (
    <DialogTrigger>
      <Button icon={SlidersHorizontalIcon}>Columns</Button>
      <Popover placement="bottom end" className="w-72">
        <Dialog aria-label="Columns" className="p-2 outline-none">
          <div className="px-2 pb-2 pt-1 text-label text-faint-foreground">Columns</div>
          <ul className="flex flex-col">
            {columns?.map((c) => {
              const I = TYPE_ICON[c.type];
              return (
                <li key={c.id} className="flex h-10 items-center gap-2.5 rounded-[8px] px-2 hover:bg-subtle">
                  <I size={15} className="text-faint-foreground" />
                  <span className="flex-1 truncate text-body">{c.label}</span>
                  {!c.builtIn && <span className="text-micro text-faint-foreground">custom</span>}
                  {!c.builtIn && <IconButton icon={TrashIcon} aria-label={`Remove ${c.label}`} size="sm" className="size-7" onPress={() => remove.mutate(c.id)} />}
                  <Switch aria-label={`Show ${c.label}`} isSelected={c.visible} isDisabled={c.id === "patient"} onChange={(v) => update.mutate({ id: c.id, patch: { visible: v } })} />
                </li>
              );
            })}
          </ul>
        </Dialog>
      </Popover>
    </DialogTrigger>
  );
}
