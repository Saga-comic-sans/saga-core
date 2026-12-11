import type { Notification } from "../types";

export const toInbox = (items: Notification[]) => ({ items, unread: items.filter((n) => !n.read).length });
