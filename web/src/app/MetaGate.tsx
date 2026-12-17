import { useLayoutEffect } from "react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { syncDocumentLanguage } from "../i18n";
import { useInstanceConfig } from "../queries/hooks";

/**
 * Suspends on `/api/meta` and synchronizes i18next + `<html lang>` before first
 * paint so non-English instances render with zero EN -> FR flash.
 */
export function MetaGate({ children, fallback = null }: { children: ReactNode; fallback?: ReactNode }) {
  const { i18n } = useTranslation();
  const { language } = useInstanceConfig();

  useLayoutEffect(() => {
    syncDocumentLanguage(language, i18n);
  }, [language, i18n]);

  if (i18n.language !== language) {
    return <>{fallback}</>;
  }

  return <>{children}</>;
}
