import { ColumnsPlusRightIcon } from "@phosphor-icons/react";
import { IconButton } from "@/components/ui/button";
import { Tooltip } from "@/components/ui/overlays";

export function AddColumnButton() {
  return (
    <Tooltip content="Add a column to the patient schema">
      <IconButton icon={ColumnsPlusRightIcon} aria-label="Add column" variant="outline" size="sm" isDisabled />
    </Tooltip>
  );
}
