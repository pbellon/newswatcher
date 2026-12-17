import { Activity, Suspense, ViewTransition, startTransition, useCallback, useDeferredValue, useMemo } from "react";
import { useQuery, useSuspenseInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { Story } from "../api/types";
import { QueryErrorBoundary } from "../app/QueryErrorBoundary";
import { MemoryListSkeleton, MemoryTabs, MemoryToolbar, MemoryView } from "../components/MemoryView";
import type { MemoryTab } from "../components/MemoryView";
import styles from "../components/MemoryView.module.css";
import { PageHeader } from "../components/PageHeader";
import type { StoryPatchFn } from "../components/StoryCard";
import { useToast } from "../components/Toast";
import { useSearchInput, useUrlParams } from "../hooks/useUrlState";
import { translateError } from "../i18n";
import { useInstanceConfig } from "../queries/hooks";
import type { StoriesFilterKey } from "../queries/keys";
import { usePatchStoryMutation } from "../queries/mutations";
import { memoryCountsQueryOptions, storiesInfiniteQueryOptions } from "../queries/options";

const PAGE_SIZE = 50;

interface MemoryTabResultsProps {
  tab: MemoryTab;
  filters: StoriesFilterKey;
  isDeferredStale: boolean;
  hasFilters: boolean;
  onClearFilters: () => void;
}

function MemoryTabResults({ tab, filters, isDeferredStale, hasFilters, onClearFilters }: MemoryTabResultsProps) {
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
    <MemoryView
      tab={tab}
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
      onClearFilters={onClearFilters}
      onCopyError={onCopyError}
    />
  );
}

interface MemoryTabPanelProps {
  tab: MemoryTab;
  domainId: string;
  topic: string;
  q: string;
  hasFilters: boolean;
  onClearFilters: () => void;
}

function MemoryTabPanel({ tab, domainId, topic, q, hasFilters, onClearFilters }: MemoryTabPanelProps) {
  const { t } = useTranslation();
  const filters = useMemo<StoriesFilterKey>(
    () => ({
      domain: domainId,
      saved: tab === "saved" ? true : undefined,
      viewed: tab === "viewed" ? true : undefined,
      topic,
      q,
    }),
    [domainId, tab, topic, q],
  );
  const deferredFilters = useDeferredValue(filters);
  const isDeferredStale = deferredFilters !== filters;

  return (
    <div id={`memory-panel-${tab}`} role="tabpanel" aria-labelledby={`tab-${tab}`} className={styles.panel}>
      <p className={styles.hint}>{tab === "saved" ? t("memory.tabs.savedHint") : t("memory.tabs.viewedHint")}</p>
      <QueryErrorBoundary title={t("memory.loadErrorTitle")} resetKey={`${tab}:${JSON.stringify(deferredFilters)}`}>
        <Suspense fallback={<MemoryListSkeleton />}>
          <MemoryTabResults
            tab={tab}
            filters={deferredFilters}
            isDeferredStale={isDeferredStale}
            hasFilters={hasFilters}
            onClearFilters={onClearFilters}
          />
        </Suspense>
      </QueryErrorBoundary>
    </div>
  );
}

/** Saved ("To explore") and Viewed ("History") memory views. */
export function MemoryPage() {
  const { t } = useTranslation();
  const { domain, locale } = useInstanceConfig();
  const { get, set, clear } = useUrlParams();

  const tab: MemoryTab = get("tab") === "viewed" ? "viewed" : "saved";
  const topic = get("topic");
  const qParam = get("q");
  const [qInput, setQInput] = useSearchInput(qParam, (v) => set({ q: v }));

  // Fetch tab counts in parallel with the tab lists to avoid waterfalls.
  const countsQuery = useQuery(memoryCountsQueryOptions(domain.id));
  const hasFilters = !!(topic || qParam);

  const selectTab = useCallback(
    (next: MemoryTab) => {
      startTransition(() => {
        set({ tab: next === "saved" ? null : next });
      });
    },
    [set],
  );

  const onClearFilters = useCallback(() => {
    setQInput("");
    clear(["tab"]);
  }, [setQInput, clear]);

  return (
    <div className={styles.page}>
      <PageHeader eyebrow={t("memory.eyebrow")} title={t("memory.title")} subtitle={t("memory.subtitle")} />

      <MemoryTabs tab={tab} counts={countsQuery.data} locale={locale} onSelect={selectTab} />

      <div className={styles.panel}>
        <MemoryToolbar
          topics={domain.topics}
          topic={topic}
          qInput={qInput}
          onQueryChange={setQInput}
          onTopicChange={(value) => set({ topic: value })}
        />
      </div>

      {/* Preserve expanded card state across Saved <-> Viewed tab switches. */}
      <ViewTransition>
        <Activity mode={tab === "saved" ? "visible" : "hidden"}>
          <MemoryTabPanel
            tab="saved"
            domainId={domain.id}
            topic={topic}
            q={qParam}
            hasFilters={hasFilters}
            onClearFilters={onClearFilters}
          />
        </Activity>
        <Activity mode={tab === "viewed" ? "visible" : "hidden"}>
          <MemoryTabPanel
            tab="viewed"
            domainId={domain.id}
            topic={topic}
            q={qParam}
            hasFilters={hasFilters}
            onClearFilters={onClearFilters}
          />
        </Activity>
      </ViewTransition>
    </div>
  );
}
