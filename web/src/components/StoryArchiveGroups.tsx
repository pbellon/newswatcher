import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import type { Story, Topic } from "../api/types";
import { formatLongDate, formatNumber } from "../lib/format";
import { findTopicName } from "../lib/stories";
import { Button } from "./Button";
import { IconChevronRight, IconSearch } from "./Icons";
import { StaleRegion } from "./StaleRegion";
import { EmptyState, LoadingRegion, StorySkeleton } from "./States";
import { StoryCard } from "./StoryCard";
import type { StoryPatchFn } from "./StoryCard";
import styles from "./ExploreView.module.css";

export interface StoryArchiveGroupsProps {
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
  onReset: () => void;
  onCopyError?: () => void;
}

export function ExploreResultsSkeleton() {
  const { t } = useTranslation();
  return (
    <LoadingRegion label={t("explore.loading")}>
      <StorySkeleton />
      <StorySkeleton />
      <StorySkeleton />
    </LoadingRegion>
  );
}

/** Pure date-grouped story archive list with Load more pagination. */
export function StoryArchiveGroups({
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
  onReset,
  onCopyError,
}: StoryArchiveGroupsProps) {
  const { t } = useTranslation();

  const groups = useMemo(() => {
    const out: { day: string; stories: Story[] }[] = [];
    for (const s of stories) {
      const day = s.edition_date || "";
      const last = out[out.length - 1];
      if (last && last.day === day) last.stories.push(s);
      else out.push({ day, stories: [s] });
    }
    return out;
  }, [stories]);

  if (stories.length === 0) {
    return (
      <StaleRegion stale={stale}>
        <EmptyState
          title={hasFilters ? t("explore.empty.noResultsTitle") : t("explore.empty.noArchiveTitle")}
          icon={<IconSearch size={22} />}
          action={
            hasFilters ? (
              <Button variant="secondary" onClick={onReset}>
                {t("app.clearFilters")}
              </Button>
            ) : undefined
          }
        >
          {hasFilters ? t("explore.empty.noResultsBody") : t("explore.empty.noArchiveBody")}
        </EmptyState>
      </StaleRegion>
    );
  }

  return (
    <StaleRegion stale={stale} className={styles.results}>
      {groups.map((g) => (
        <section key={g.day || "unknown"} className={styles.group} aria-labelledby={`day-${g.day || "unknown"}`}>
          <div className={styles.dayHeading}>
            <h2 id={`day-${g.day || "unknown"}`} className={styles.dayTitle}>
              {g.day ? formatLongDate(g.day, locale) : t("explore.unknownDate")}
            </h2>
            <span className={styles.dayMeta}>
              <span className={styles.dayCount}>{t("counts.story", { count: g.stories.length })}</span>
              {g.day ? (
                <Link to={`/editions/${g.day}`} className={styles.dayLink}>
                  {t("explore.viewEdition")}
                  <IconChevronRight size={13} />
                </Link>
              ) : null}
            </span>
          </div>
          <div>
            {g.stories.map((s) => (
              <StoryCard
                key={s.id}
                story={s}
                variant="search"
                topicLabel={findTopicName(topics, s.topic)}
                locale={locale}
                timeZone={timeZone}
                onPatch={onPatch}
                onCopyError={onCopyError}
              />
            ))}
          </div>
        </section>
      ))}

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
