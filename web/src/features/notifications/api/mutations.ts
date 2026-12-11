// Invalidation map.
// | mutation                 | keys                    |
// | useMarkNotificationsRead | notificationsKeys.all   |
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { translate, useLocale } from "@/i18n";
import { notificationsKeys } from "./keys";
import { notificationsService } from "./service";

export function useMarkNotificationsRead() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: (ids?: string[]) => notificationsService.markRead(ids),
    onSettled: () => qc.invalidateQueries({ queryKey: notificationsKeys.all }),
    onError: (e) => toast.error(translate(locale, "notifications.markFailed"), { description: e.message }),
  });
}
