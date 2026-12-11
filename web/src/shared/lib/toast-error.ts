import { toast } from "sonner";
import { isApiError, isSecondFactorRequired } from "@/shared/api/errors";

/**
 * onError for mutations: toast the node's message. Skipped for `second_factor_required` (the
 * second-factor dialog opens instead), and for 422 when the form shows the fields inline.
 */
export const toastError =
  (title: string, fieldsShownInline = false) =>
  (e: Error): void => {
    if (isSecondFactorRequired(e) || (fieldsShownInline && isApiError(e, 422))) return;
    toast.error(title, { description: e.message || "Try again in a moment." });
  };
