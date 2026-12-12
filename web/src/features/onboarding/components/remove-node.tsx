import { useState } from "react";
import { TrashIcon } from "@phosphor-icons/react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/overlays";
import { useT } from "@/i18n";
import { useRemoveNode } from "../api/mutations";
import { useProvisionedNodes } from "../api/queries";

/**
 * Remove a node this machine's provisioner started: PD decommissions it (another node takes over what it owned),
 * then its containers and volumes go. Renders nothing for other nodes or when no provisioner runs.
 */
export function RemoveHospitalNode({ node, name }: { node: string; name: string }) {
  const t = useT();
  const { data: jobs } = useProvisionedNodes(true);
  const remove = useRemoveNode();
  const [open, setOpen] = useState(false);
  const job = jobs?.find((j) => j.id === node && j.status !== "removed");
  if (!job) return null;
  return (
    <>
      <Button size="sm" variant="ghost" icon={TrashIcon} className="col-span-2" onPress={() => setOpen(true)}>{t("register.remove")}</Button>
      <Dialog
        isOpen={open}
        onOpenChange={setOpen}
        title={t("register.removeTitle", { name })}
        description={t("register.removeBody", { node })}
        footer={(close) => (
          <>
            <Button variant="ghost" onPress={close}>{t("register.close")}</Button>
            <Button
              variant="primary"
              icon={TrashIcon}
              isDisabled={remove.isPending}
              onPress={() =>
                remove.mutate(node, {
                  onSuccess: () => {
                    toast.success(t("register.removed", { name }));
                    close();
                  },
                  onError: (e) => toast.error(t("register.removeFailed"), { description: e.message }),
                })
              }
            >
              {remove.isPending ? t("register.removing") : t("register.removeConfirm")}
            </Button>
          </>
        )}
      >
        <p className="text-body text-muted-foreground">{t("register.removeWarning")}</p>
      </Dialog>
    </>
  );
}
