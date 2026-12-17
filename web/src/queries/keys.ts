import type { Importance } from "../api/types";

export interface StoriesFilterKey {
  domain: string;
  saved?: boolean;
  viewed?: boolean;
  topic?: string;
  importance?: Importance | "";
  from?: string;
  to?: string;
  q?: string;
}

/** Hierarchical TanStack Query keys for targeted reads and invalidations. */
export const queryKeys = {
  meta: ["meta"] as const,
  status: (domain: string) => ["status", domain] as const,
  editions: (domain: string) => ["editions", domain] as const,
  editionAll: (domain: string) => ["edition", domain] as const,
  edition: (domain: string, date?: string) => ["edition", domain, date ?? "latest"] as const,
  storiesAll: (domain: string) => ["stories", domain] as const,
  stories: (filters: StoriesFilterKey) => ["stories", filters.domain, filters] as const,
  memoryCounts: (domain: string) => ["memoryCounts", domain] as const,
  runs: (domain: string) => ["runs", domain] as const,
};
