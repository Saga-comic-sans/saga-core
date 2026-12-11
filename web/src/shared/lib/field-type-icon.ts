import { CalendarBlankIcon, CheckSquareIcon, HashIcon, ListBulletsIcon, PaperclipIcon, TextTIcon, UserIcon, type Icon } from "@phosphor-icons/react";
import type { components } from "@/shared/api/schema.gen";

/** Icon of a field type: patient table columns and workflow form fields. */
export const TYPE_ICON: Record<components["schemas"]["ColumnType"], Icon> = {
  text: TextTIcon,
  number: HashIcon,
  date: CalendarBlankIcon,
  select: ListBulletsIcon,
  person: UserIcon,
  file: PaperclipIcon,
  checkbox: CheckSquareIcon,
};
