import { CalendarBlankIcon, CheckSquareIcon, HashIcon, ListBulletsIcon, PaperclipIcon, TextTIcon, UserIcon, type Icon } from "@phosphor-icons/react";
import type { components } from "@/shared/api/schema.gen";

export const TYPE_ICON: Record<components["schemas"]["ColumnType"], Icon> = {
  text: TextTIcon,
  number: HashIcon,
  date: CalendarBlankIcon,
  select: ListBulletsIcon,
  person: UserIcon,
  file: PaperclipIcon,
  checkbox: CheckSquareIcon,
};
