import { useState } from "react";
import { useRouter } from "@tanstack/react-router";
import { Form } from "react-aria-components";
import { ShieldCheckIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { TextField } from "@/components/ui/fields";
import { Dialog } from "@/components/ui/overlays";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { useSecondFactorStore } from "@/shared/stores/second-factor-store";
import { useDemoSecondFactorCode } from "../api/queries";
import { useVerifySecondFactor } from "../api/mutations";

/**
 * Asks for the 6-digit code when the node answers 403 `second_factor_required` (patient data needs it).
 * On success every query refetches and the route loaders run again; a failed write can be repeated.
 */
export function SecondFactorDialog() {
  const t = useT();
  const router = useRouter();
  const isOpen = useSecondFactorStore((s) => s.isRequired);
  const setRequired = useSecondFactorStore((s) => s.setRequired);
  const demo = useDemoSecondFactorCode(isOpen);
  const verify = useVerifySecondFactor();
  const [code, setCode] = useState("");
  const error = verify.error
    ? isApiError(verify.error, 422) || isApiError(verify.error, 403) || isApiError(verify.error, 400)
      ? (verify.error.fields?.code ?? t("auth.secondFactor.wrong"))
      : verify.error.message
    : undefined;

  const close = () => {
    setRequired(false);
    setCode("");
    verify.reset();
  };
  const submit = () =>
    verify.mutate(code, {
      onSuccess: () => {
        close();
        router.invalidate();
      },
    });

  return (
    <Dialog isOpen={isOpen} onOpenChange={(o) => !o && close()} size="sm" title={t("auth.secondFactor.title")} description={t("auth.secondFactor.description")}>
      <Form
        className="flex flex-col gap-4 pb-2"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <TextField
          label={t("auth.secondFactor.code")}
          value={code}
          onChange={(v) => setCode(v.replace(/\D/g, "").slice(0, 6))}
          inputMode="numeric"
          autoComplete="one-time-code"
          autoFocus
          inputClassName="font-mono tracking-[0.3em]"
          isInvalid={!!error}
          errorMessage={error}
        />
        {demo.data ? (
          <div className="flex items-center justify-between gap-3 rounded-panel bg-muted px-3 py-2.5">
            <span className="text-meta text-muted-foreground">{t("auth.secondFactor.demo", { code: demo.data })}</span>
            <Button size="sm" onPress={() => setCode(demo.data ?? "")}>{t("auth.secondFactor.fill")}</Button>
          </div>
        ) : null}
        <div className="-mx-6 flex justify-end gap-2 border-t border-separator px-6 pt-4">
          <Button variant="ghost" onPress={close}>{t("auth.secondFactor.later")}</Button>
          <Button variant="primary" type="submit" icon={ShieldCheckIcon} isDisabled={code.length !== 6 || verify.isPending}>
            {verify.isPending ? t("auth.secondFactor.checking") : t("auth.secondFactor.verify")}
          </Button>
        </div>
      </Form>
    </Dialog>
  );
}
