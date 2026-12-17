import { useEffect, useRef, useState } from "react";
import type { KeyboardEvent } from "react";
import { Trans, useTranslation } from "react-i18next";
import type { Story, Topic } from "../api/types";
import { copyText } from "../lib/clipboard";
import { formatNumber } from "../lib/format";
import { storiesToMarkdown } from "../lib/markdown";
import { findTopicName } from "../lib/stories";
import { Button } from "./Button";
import { IconBookmark, IconCheck, IconCopy, IconSearch } from "./Icons";
import { StaleRegion } from "./StaleRegion";
import { EmptyState, LoadingRegion, StorySkeleton } from "./States";
import { StoryCard } from "./StoryCard";
import type { StoryPatchFn } from "./StoryCard";
import { TopicFilter } from "./TopicFilter";
import styles from "./MemoryView.module.css";

export type MemoryTab = "saved" | "viewed";

const TABS: { id: MemoryTab; labelKey: "memory.tabs.saved" | "memory.tabs.viewed" }[] = [
  { id: "saved", labelKey: "memory.tabs.saved" },
  { id: "viewed", labelKey: "memory.tabs.viewed" },
];

export interface MemoryTabsProps {
  tab: MemoryTab;
  counts?: Record<MemoryTab, number>;
  locale: string;
  onSelect: (tab: MemoryTab) => void;
}

/** Accessible tab bar for Saved / Viewed memory views with arrow-key navigation. */
export function MemoryTabs({ tab, counts, locale, onSelect }: MemoryTabsProps) {
  const { t } = useTranslation();
  const tabRefs = useRef<Record<MemoryTab, HTMLButtonElement | null>>({ saved: null, viewed: null });

  const onTabKey = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight" && e.key !== "Home" && e.key !== "End") return;
    e.preventDefault();
    const idx = TABS.findIndex((item) => item.id === tab);
    let nextIdx = idx;
    if (e.key === "ArrowRight") nextIdx = (idx + 1) % TABS.length;
    if (e.key === "ArrowLeft") nextIdx = (idx - 1 + TABS.length) % TABS.length;
    if (e.key === "Home") nextIdx = 0;
    if (e.key === "End") nextIdx = TABS.length - 1;
    const next = TABS[nextIdx].id;
    onSelect(next);
    tabRefs.current[next]?.focus();
  };

  return (
    <div className={styles.tabs} role="tablist" aria-label={t("memory.tabsLabel")}>
      {TABS.map((item) => {
        const active = tab === item.id;
        return (
          <button
            key={item.id}
            ref={(el) => {
              tabRefs.current[item.id] = el;
            }}
            type="button"
            role="tab"
            id={`tab-${item.id}`}
            aria-selected={active}
            aria-controls={`memory-panel-${item.id}`}
            tabIndex={active ? 0 : -1}
            className={`${styles.tab} ${active ? styles.tabActive : ""}`}
            onClick={() => onSelect(item.id)}
            onKeyDown={onTabKey}
          >
            {item.id === "saved" ? <IconBookmark size={15} filled={active} /> : <IconCheck size={15} />}
            {t(item.labelKey)}
            {counts ? <span className={styles.tabCount}>{formatNumber(counts[item.id], locale)}</span> : null}
          </button>
        );
      })}
    </div>
  );
}

export interface MemoryToolbarProps {
  topics: Topic[];
  topic: string;
  qInput: string;
  onQueryChange: (value: string) => void;
  onTopicChange: (value: string) => void;
}

export function MemoryToolbar({ topics, topic, qInput, onQueryChange, onTopicChange }: MemoryToolbarProps) {
  const { t } = useTranslation();
  return (
    <form className={styles.toolbar} aria-label={t("memory.searchLabel")} onSubmit={(e) => e.preventDefault()}>
      <label className={styles.searchField}>
        <IconSearch size={16} className={styles.searchIcon} />
        <span className="visually-hidden">{t("memory.searchLabel")}</span>
        <input
          type="search"
          className={styles.input}
          placeholder={t("memory.searchPlaceholder")}
          value={qInput}
          onChange={(e) => onQueryChange(e.target.value)}
        />
      </label>
      <TopicFilter topics={topics} value={topic} onChange={onTopicChange} />
    </form>
  );
}

export function MemoryListSkeleton() {
  return (
    <LoadingRegion>
      <div className={styles.list}>
        <StorySkeleton />
        <StorySkeleton />
        <StorySkeleton />
      </div>
    </LoadingRegion>
  );
}

export interface MemoryViewProps {
  tab: MemoryTab;
  stories: Story[];
  total: number;
  topics: Topic[];
  locale: string;
  timeZone: string;
  stale: boolean;
  hasFilters: boolean;
  hasNextPage: boolean;
  loadingMore: boolean;
  onPatch: StoryPatchFn;
  onLoadMore: () => void;
  onClearFilters: () => void;
  onCopyError?: () => void;
}

/** Pure presentational list for a single Memory tab ("Saved" or "Viewed"). */
export function MemoryView({
  tab,
  stories,
  total,
  topics,
  locale,
  timeZone,
  stale,
  hasFilters,
  hasNextPage,
  loadingMore,
  onPatch,
  onLoadMore,
  onClearFilters,
  onCopyError,
}: MemoryViewProps) {
  const { t } = useTranslation();
  const [copiedAll, setCopiedAll] = useState(false);
  const copiedTimer = useRef<number | undefined>(undefined);

  useEffect(() => () => window.clearTimeout(copiedTimer.current), []);

  const copyAll = async () => {
    const md = storiesToMarkdown(stories, (id) => findTopicName(topics, id), {
      locale,
      labels: {
        brand: t("app.brand"),
        whyItMatters: t("story.whyItMatters"),
        sources: t("story.sources"),
        tags: t("story.tags"),
        watchTag: t("story.markdownWatchTag"),
      },
    });
    if (await copyText(md)) {
      setCopiedAll(true);
      window.clearTimeout(copiedTimer.current);
      copiedTimer.current = window.setTimeout(() => setCopiedAll(false), 2000);
    } else {
      onCopyError?.();
    }
  };

  if (stories.length === 0) {
    return (
      <StaleRegion stale={stale}>
        {hasFilters ? (
          <EmptyState
            title={t("memory.empty.noResultsTitle")}
            icon={<IconSearch size={22} />}
            action={
              <Button variant="secondary" onClick={onClearFilters}>
                {t("app.clearFilters")}
              </Button>
            }
          >
            {t("memory.empty.noResultsBody", {
              tab: tab === "saved" ? t("memory.tabs.saved") : t("memory.tabs.viewed"),
            })}
          </EmptyState>
        ) : tab === "saved" ? (
          <EmptyState title={t("memory.empty.savedTitle")} icon={<IconBookmark size={22} />}>
            <Trans i18nKey="memory.empty.savedBody" components={[<strong key="save" />]} />
          </EmptyState>
        ) : (
          <EmptyState title={t("memory.empty.viewedTitle")} icon={<IconCheck size={22} />}>
            {t("memory.empty.viewedBody")}
          </EmptyState>
        )}
      </StaleRegion>
    );
  }

  return (
    <StaleRegion stale={stale} className={styles.panelBody}>
      {tab === "saved" ? (
        <div className={styles.batchBar}>
          <Button
            variant="toggle"
            tone="success"
            pressed={copiedAll}
            aria-pressed={undefined}
            icon={copiedAll ? <IconCheck size={15} /> : <IconCopy size={15} />}
            onClick={copyAll}
            className={styles.copyAll}
            title={t("memory.copyAllTitle")}
          >
            {copiedAll ? t("story.copied") : t("memory.copyAll", { count: stories.length })}
          </Button>
        </div>
      ) : null}

      <div className={styles.list}>
        {stories.map((s) => (
          <StoryCard
            key={s.id}
            story={s}
            variant="memory"
            topicLabel={findTopicName(topics, s.topic)}
            locale={locale}
            timeZone={timeZone}
            onPatch={onPatch}
            onCopyError={onCopyError}
          />
        ))}
      </div>

      <div className={styles.more}>
        <span className={styles.moreCount}>
          {t("app.progressCount", {
            shown: formatNumber(stories.length, locale),
            total: formatNumber(total, locale),
          })}
        </span>
        {hasNextPage ? (
          <Button variant="secondary" onClick={onLoadMore} disabled={loadingMore}>
            {loadingMore ? t("app.loading") : t("app.loadMore")}
          </Button>
        ) : null}
      </div>
    </StaleRegion>
  );
}
