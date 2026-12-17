import { useMemo } from "react";
import { useSuspenseQuery } from "@tanstack/react-query";
import { metaQueryOptions, resolveInstanceConfig } from "./options";
import type { InstanceConfig } from "./options";

/** Suspends on `/api/meta` and returns the resolved domain, language, locale, and timezone. */
export function useInstanceConfig(): InstanceConfig {
  const { data } = useSuspenseQuery(metaQueryOptions());
  return useMemo(() => resolveInstanceConfig(data), [data]);
}
