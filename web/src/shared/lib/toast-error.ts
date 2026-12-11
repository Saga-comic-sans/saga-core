import { toast } from "sonner";
import { isApiError, isSecondFactorRequired } from "@/shared/api/errors";

export const toastError =
  (title: string, fieldsShownInline = false) =>
  (e: Error): void => {
    if (isSecondFactorRequired(e) || (fieldsShownInline && isApiError(e, 422))) return;
    toast.error(title, { description: e.message || "Try again in a moment." });
  };
