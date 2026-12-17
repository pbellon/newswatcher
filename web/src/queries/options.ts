import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import { ApiError, api } from "../api/client";
import type { Domain, EditionDetail, Meta } from "../api/types";
import { languageToLocale, normalizeLanguage } from "../i18n";
import type { SupportedLanguage } from "../i18n";
import { queryKeys } from "./keys";
import type { StoriesFilterKey } from "./keys";

export interface InstanceConfig {
  meta: Meta;
  domain: Domain;
  language: SupportedLanguage;
  locale: string;
  timeZone: string;
}

const FALLBACK_DOMAIN: Domain = {
  id: "tech",
  name: "Tech Briefing",
  language: "en",
  topics: [
    { id: "ia", name: "Artificial Intelligence", description: "" },
    { id: "dev", name: "Software Development", description: "" },
    { id: "sys", name: "Systems & Databases", description: "" },
    { id: "secu", name: "Security", description: "" },
  ],
};

/** Resolves the active domain, UI language, Intl locale, and timezone from `/api/meta`. */
export function resolveInstanceConfig(meta: Meta): InstanceConfig {
  const domain = meta.domains.find((d) => d.id === meta.default_domain) ?? meta.domains[0] ?? FALLBACK_DOMAIN;
  const language = normalizeLanguage(domain.language);
  const locale = languageToLocale(language);
  const timeZone = meta.timezone?.trim() || "UTC";
  return { meta, domain, language, locale, timeZone };
}

export function metaQueryOptions() {
  return queryOptions({
    queryKey: queryKeys.meta,
    queryFn: ({ signal }) => api.meta(signal),
    staleTime: Infinity,
  });
}

export function statusQueryOptions(domain: string) {
  return queryOptions({
    queryKey: queryKeys.status(domain),
    queryFn: ({ signal }) => api.status(domain, signal),
    staleTime: 15_000,
  });
}

export function editionsQueryOptions(domain: string, limit = 30) {
  return queryOptions({
    queryKey: queryKeys.editions(domain),
    queryFn: ({ signal }) => api.editions(domain, limit, signal),
  });
}

/**
 * Fetches the latest edition or a specific calendar date.
 * Domain-level 404 (`edition_not_found`) resolves to `null` so the page renders
 * `<EmptyState>` instead of tripping the error boundary; 5xx and network errors
 * propagate normally.
 */
export function editionQueryOptions(domain: string, date?: string) {
  return queryOptions<EditionDetail | null>({
    queryKey: queryKeys.edition(domain, date),
    queryFn: async ({ signal }) => {
      try {
        return date ? await api.edition(date, domain, signal) : await api.latestEdition(domain, signal);
      } catch (err) {
        if (err instanceof ApiError && err.isNotFound) return null;
        throw err;
      }
    },
  });
}

export function storiesInfiniteQueryOptions(filters: StoriesFilterKey, pageSize = 50) {
  return infiniteQueryOptions({
    queryKey: queryKeys.stories(filters),
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) =>
      api.stories(
        {
          ...filters,
          limit: pageSize,
          offset: pageParam,
        },
        signal,
      ),
    getNextPageParam: (lastPage, allPages) => {
      const loaded = allPages.reduce((sum, page) => sum + (page.stories?.length ?? 0), 0);
      return loaded < lastPage.total ? loaded : undefined;
    },
  });
}

export function memoryCountsQueryOptions(domain: string) {
  return queryOptions({
    queryKey: queryKeys.memoryCounts(domain),
    queryFn: async ({ signal }) => {
      const [saved, viewed] = await Promise.all([
        api.stories({ domain, saved: true, limit: 1 }, signal),
        api.stories({ domain, viewed: true, limit: 1 }, signal),
      ]);
      return { saved: saved.total, viewed: viewed.total };
    },
  });
}

export function runsQueryOptions(domain: string, limit = 30) {
  return queryOptions({
    queryKey: queryKeys.runs(domain),
    queryFn: ({ signal }) => api.runs(domain, limit, signal),
  });
}
