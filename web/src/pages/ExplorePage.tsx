import { Suspense, useCallback, useDeferredValue, useMemo } from "react";
import { useInfiniteQuery, useSuspenseInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { Importance, Story } from "../api/types";
import { QueryErrorBoundary } from "../app/QueryErrorBoundary";
import { ExploreFilters } from "../components/ExploreFilters";
import styles from "../components/ExploreView.module.css";
import { PageHeader } from "../components/PageHeader";
import { ExploreResultsSkeleton, StoryArchiveGroups } from "../components/StoryArchiveGroups";
import type { StoryPatchFn } from "../components/StoryCard";
import { useToast } from "../components/Toast";
import { useSearchInput, useUrlParams } from "../hooks/useUrlState";
import { translateError } from "../i18n";
import { useInstanceConfig } from "../queries/hooks";
import type { StoriesFilterKey } from "../queries/keys";
import { usePatchStoryMutation } from "../queries/mutations";
import { storiesInfiniteQueryOptions } from "../queries/options";

const PAGE_SIZE = 50;

function parseImportance(value: string): Importance | "" {
  return value === "top" || value === "standard" || value === "brief" ? value : "";
}

/** Reads the cached total from the active infinite query without triggering fetches or throwing. */
function ExploreResultCount({ filters }: { filters: StoriesFilterKey }) {
  const { t } = useTranslation();
  const { data } = useInfiniteQuery({
    ...storiesInfiniteQueryOptions(filters, PAGE_SIZE),
    enabled: false,
  });
  const total = data?.pages[0]?.total;
  if (total === undefined) return null;
  return (
    <span className={styles.total} aria-live="polite">
      {t("counts.story", { count: total })}
    </span>
  );
}

interface ExploreResultsProps {
  filters: StoriesFilterKey;
  isDeferredStale: boolean;
  hasFilters: boolean;
  onReset: () => void;
}

function ExploreResults({ filters, isDeferredStale, hasFilters, onReset }: ExploreResultsProps) {
  const { t } = useTranslation();
  const { domain, locale, timeZone } = useInstanceConfig();
  const { notify } = useToast();
  const patchMutation = usePatchStoryMutation(domain.id);

  const { data, isFetching, isFetchingNextPage, hasNextPage, fetchNextPage } = useSuspenseInfiniteQuery(
    storiesInfiniteQueryOptions(filters, PAGE_SIZE),
  );

  const stories = useMemo(() => {
    const seen = new Set<number>();
    const out: Story[] = [];
    for (const page of data.pages) {
      for (const story of page.stories ?? []) {
        if (!seen.has(story.id)) {
          seen.add(story.id);
          out.push(story);
        }
      }
    }
    return out;
  }, [data.pages]);

  const total = data.pages[data.pages.length - 1]?.total ?? 0;

  const onPatch = useCallback<StoryPatchFn>(
    (story, patch, options) => {
      patchMutation.mutate({ story, patch, silent: options?.silent });
    },
    [patchMutation],
  );

  const onLoadMore = useCallback(() => {
    void fetchNextPage().then((res) => {
      if (res.isError) {
        notify(t("errors.loadMoreFailed", { reason: translateError(res.error, t) }), "error");
      }
    });
  }, [fetchNextPage, notify, t]);

  const onCopyError = useCallback(() => {
    notify(t("errors.clipboardDenied"), "error");
  }, [notify, t]);

  return (
    <StoryArchiveGroups
      stories={stories}
      total={total}
      topics={domain.topics}
      locale={locale}
      timeZone={timeZone}
      stale={isDeferredStale || (isFetching && !isFetchingNextPage)}
      hasFilters={hasFilters}
      hasNextPage={hasNextPage}
      loadingMore={isFetchingNextPage}
      onPatch={onPatch}
      onLoadMore={onLoadMore}
      onReset={onReset}
      onCopyError={onCopyError}
    />
  );
}

/** Archive search view over all generated stories across editions. */
export function ExplorePage() {
  const { t } = useTranslation();
  const { domain } = useInstanceConfig();
  const { get, set, clear } = useUrlParams();

  const topic = get("topic");
  const importance = parseImportance(get("importance"));
  const from = get("from");
  const to = get("to");
  const qParam = get("q");
  const [qInput, setQInput] = useSearchInput(qParam, (v) => set({ q: v }));

  const filters = useMemo<StoriesFilterKey>(
    () => ({ domain: domain.id, topic, importance, from, to, q: qParam }),
    [domain.id, topic, importance, from, to, qParam],
  );
  const deferredFilters = useDeferredValue(filters);
  const isDeferredStale = deferredFilters !== filters;
  const hasFilters = !!(topic || importance || from || to || qParam);

  const onReset = useCallback(() => {
    setQInput("");
    clear();
  }, [setQInput, clear]);

  return (
    <div className={styles.page}>
      <PageHeader eyebrow={t("explore.eyebrow")} title={t("explore.title")} subtitle={t("explore.subtitle")} />

      <ExploreFilters
        topics={domain.topics}
        qInput={qInput}
        topic={topic}
        importance={importance}
        from={from}
        to={to}
        hasFilters={hasFilters}
        countSlot={<ExploreResultCount filters={deferredFilters} />}
        onQueryChange={setQInput}
        onTopicChange={(value) => set({ topic: value })}
        onImportanceChange={(value) => set({ importance: value })}
        onFromChange={(value) => set({ from: value })}
        onToChange={(value) => set({ to: value })}
        onReset={onReset}
      />

      <QueryErrorBoundary title={t("explore.loadErrorTitle")} resetKey={JSON.stringify(deferredFilters)}>
        <Suspense fallback={<ExploreResultsSkeleton />}>
          <ExploreResults
            filters={deferredFilters}
            isDeferredStale={isDeferredStale}
            hasFilters={hasFilters}
            onReset={onReset}
          />
        </Suspense>
      </QueryErrorBoundary>
    </div>
  );
}
