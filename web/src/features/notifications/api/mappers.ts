import type { Notification } from "../types";

// Schema type -> UI type: the list plus its unread count.
export const toInbox = (items: Notification[]) => ({ items, unread: items.filter((n) => !n.read).length });
