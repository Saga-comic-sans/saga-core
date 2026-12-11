import { useRouter, type ErrorComponentProps } from "@tanstack/react-router";
import { useQueryErrorResetBoundary } from "@tanstack/react-query";
import { ErrorState } from "@/components/ui/feedback";
import { useT } from "@/i18n";
import { isApiError, isSecondFactorRequired } from "@/shared/api/errors";

/** Error component of a page route: the node's message and a retry that reruns the loader. */
export function RouteError({ error }: ErrorComponentProps) {
  const t = useT();
  const router = useRouter();
  const { reset } = useQueryErrorResetBoundary();
  const retry = () => {
    reset();
    router.invalidate();
  };
  if (isSecondFactorRequired(error)) return <ErrorState title={t("auth.secondFactor.needed")} description={t("auth.secondFactor.neededHint")} onRetry={retry} />;
  if (isApiError(error, 404)) return <ErrorState title={t("common.notFound")} description={error.message} onRetry={retry} />;
  return <ErrorState description={error instanceof Error ? error.message : undefined} onRetry={retry} />;
}
