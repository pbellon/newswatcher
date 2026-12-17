import { ViewTransition, useMemo } from "react";
import { Trans, useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import type { Edition, Story, Topic } from "../api/types";
import { formatLongDate, formatTime } from "../lib/format";
import { findTopicName, isActiveStory } from "../lib/stories";
import { Button } from "./Button";
import { EditionNav } from "./EditionNav";
import { HandledSection } from "./HandledSection";
import { IconAlert, IconCheck, IconCheckAll } from "./Icons";
import { PageHeader, SectionHeading } from "./PageHeader";
import { StaleRegion } from "./StaleRegion";
import { EmptyState, LoadingRegion, Skeleton, StorySkeleton } from "./States";
import { StoryCard } from "./StoryCard";
import type { StoryPatchFn } from "./StoryCard";
import { TopicFilter } from "./TopicFilter";
import styles from "./BriefingView.module.css";

export interface BriefingViewProps {
  edition: Edition;
  stories: Story[];
  editions: Edition[];
  prevDate: string | null;
  nextDate: string | null;
  domainName: string;
  topics: Topic[];
  locale: string;
  timeZone: string;
  topic: string;
  stale: boolean;
  marking: boolean;
  onSelectTopic: (topic: string) => void;
  onSelectDate: (date: string) => void;
  onMarkAll: (read: boolean) => void;
  onTriage: StoryPatchFn;
  onRestorePatch: StoryPatchFn;
  onCopyError?: () => void;
}

export function BriefingSkeleton() {
  const { t } = useTranslation();
  return (
    <LoadingRegion label={t("briefing.loading")}>
      <div className={styles.headerSkeleton}>
        <Skeleton width="10rem" height="0.8rem" />
        <Skeleton width="min(28rem, 80%)" height="2.4rem" />
        <Skeleton width="16rem" height="0.9rem" />
      </div>
      <div className={styles.layout}>
        <div className={styles.column}>
          <div className={styles.topGrid}>
            <StorySkeleton variant="top" />
            <StorySkeleton variant="top" />
            <StorySkeleton variant="top" />
          </div>
          <div className={styles.section}>
            <StorySkeleton />
            <StorySkeleton />
          </div>
        </div>
      </div>
    </LoadingRegion>
  );
}

/** Pure presentational briefing layout (edition header, triage flow, handled drawer). */
export function BriefingView({
  edition,
  stories,
  editions,
  prevDate,
  nextDate,
  domainName,
  topics,
  locale,
  timeZone,
  topic,
  stale,
  marking,
  onSelectTopic,
  onSelectDate,
  onMarkAll,
  onTriage,
  onRestorePatch,
  onCopyError,
}: BriefingViewProps) {
  const { t } = useTranslation();

  const { top, standard, brief, counts, unread, restCount, handled } = useMemo(() => {
    const byRank = (a: Story, b: Story) => a.rank - b.rank;
    const active = stories.filter(isActiveStory);
    const topStories = active.filter((s) => s.importance === "top").sort(byRank);
    const rest = active.filter((s) => s.importance !== "top");
    const topicCounts: Record<string, number> = {};
    for (const s of rest) topicCounts[s.topic] = (topicCounts[s.topic] ?? 0) + 1;
    const matchesTopic = (s: Story) => !topic || s.topic === topic;
    return {
      top: topStories,
      standard: rest.filter((s) => s.importance === "standard" && matchesTopic(s)).sort(byRank),
      brief: rest.filter((s) => s.importance === "brief" && matchesTopic(s)).sort(byRank),
      counts: topicCounts,
      unread: active.length,
      restCount: rest.length,
      handled: stories.filter((s) => !isActiveStory(s)),
    };
  }, [stories, topic]);

  const total = stories.length;
  const progress = total > 0 ? Math.round(((total - unread) / total) * 100) : 0;
  const allHandled = total > 0 && unread === 0;
  const filteredEmpty = !!topic && restCount > 0 && standard.length === 0 && brief.length === 0;

  return (
    <StaleRegion stale={stale} className={styles.page}>
      <PageHeader
        eyebrow={
          <>
            <span>{t("briefing.eyebrow")}</span>
            <span className={styles.dotSep} aria-hidden="true" />
            <span className={styles.eyebrowMuted}>{domainName}</span>
          </>
        }
        title={formatLongDate(edition.date, locale)}
        subtitle={
          <span className={styles.subtitle}>
            <span>{t("briefing.generatedAt", { time: formatTime(edition.generated_at, locale, timeZone) })}</span>
            <span aria-hidden="true">·</span>
            <span>{t("counts.story", { count: total })}</span>
            <span aria-hidden="true">·</span>
            {unread > 0 ? (
              <span className={styles.unread}>{t("counts.unread", { count: unread })}</span>
            ) : (
              <span className={styles.allRead}>{t("briefing.allHandled")}</span>
            )}
          </span>
        }
        aside={
          <div className={styles.toolbar}>
            <EditionNav
              currentEdition={edition}
              editions={editions}
              prevDate={prevDate}
              nextDate={nextDate}
              locale={locale}
              onSelectDate={onSelectDate}
            />
            {unread > 0 ? (
              <Button
                variant="primary"
                icon={<IconCheckAll size={16} />}
                onClick={() => onMarkAll(true)}
                disabled={marking}
              >
                {t("briefing.markAllRead")}
              </Button>
            ) : total > 0 ? (
              <Button
                variant="ghost"
                onClick={() => onMarkAll(false)}
                disabled={marking}
                title={t("briefing.restoreAllTitle")}
              >
                {t("briefing.restoreAll")}
              </Button>
            ) : null}
          </div>
        }
      />

      <div className={styles.progress} aria-hidden="true">
        <span className={styles.progressBar} style={{ width: `${progress}%` }} />
      </div>

      {edition.status && edition.status !== "ok" ? (
        <div className={styles.notice} role="note">
          <IconAlert size={16} />
          <span>
            {edition.status === "partial" ? t("briefing.partialNotice") : t("briefing.errorNotice")}{" "}
            <Link to="/runs">{t("briefing.viewRuns")}</Link>
          </span>
        </div>
      ) : null}

      {total === 0 ? (
        <EmptyState title={t("briefing.empty.noStoriesTitle")}>{t("briefing.empty.noStoriesBody")}</EmptyState>
      ) : (
        <div className={styles.layout}>
          <div className={styles.column}>
            <ViewTransition>
              {allHandled ? (
                <section className={styles.done} aria-live="polite">
                  <span className={styles.doneIcon} aria-hidden="true">
                    <IconCheck size={22} />
                  </span>
                  <h2 className={styles.doneTitle}>{t("briefing.done.title")}</h2>
                  <p className={styles.doneText}>
                    <Trans
                      i18nKey="briefing.done.body"
                      count={total}
                      components={[<Link key="explore" to="/explore" />, <Link key="memory" to="/memory" />]}
                    />
                  </p>
                </section>
              ) : null}

              {top.length > 0 ? (
                <section className={styles.section} aria-labelledby="section-top">
                  <SectionHeading
                    id="section-top"
                    title={t("briefing.sections.top")}
                    hint={t("briefing.sections.topHint")}
                  />
                  <div className={styles.topGrid}>
                    {top.map((s) => (
                      <StoryCard
                        key={s.id}
                        story={s}
                        variant="top"
                        rank={s.rank}
                        topicLabel={findTopicName(topics, s.topic)}
                        locale={locale}
                        timeZone={timeZone}
                        onPatch={onTriage}
                        onCopyError={onCopyError}
                      />
                    ))}
                  </div>
                </section>
              ) : null}

              {restCount > 0 || topic ? (
                <div className={styles.filterBar}>
                  <TopicFilter topics={topics} value={topic} onChange={onSelectTopic} counts={counts} />
                </div>
              ) : null}

              {filteredEmpty ? (
                <p className={styles.filterEmpty}>
                  {t("briefing.filterEmpty")}{" "}
                  <button type="button" className={styles.inlineLink} onClick={() => onSelectTopic("")}>
                    {t("briefing.showAllTopics")}
                  </button>
                </p>
              ) : null}

              {standard.length > 0 ? (
                <section className={styles.section} aria-labelledby="section-standard">
                  <SectionHeading
                    id="section-standard"
                    title={t("briefing.sections.standard")}
                    count={standard.length}
                  />
                  <div>
                    {standard.map((s) => (
                      <StoryCard
                        key={s.id}
                        story={s}
                        variant="standard"
                        topicLabel={findTopicName(topics, s.topic)}
                        locale={locale}
                        timeZone={timeZone}
                        onPatch={onTriage}
                        onCopyError={onCopyError}
                      />
                    ))}
                  </div>
                </section>
              ) : null}

              {brief.length > 0 ? (
                <section className={styles.section} aria-labelledby="section-brief">
                  <SectionHeading
                    id="section-brief"
                    title={t("briefing.sections.brief")}
                    count={brief.length}
                    hint={t("briefing.sections.briefHint")}
                  />
                  <div>
                    {brief.map((s) => (
                      <StoryCard
                        key={s.id}
                        story={s}
                        variant="brief"
                        topicLabel={findTopicName(topics, s.topic)}
                        locale={locale}
                        timeZone={timeZone}
                        onPatch={onTriage}
                        onCopyError={onCopyError}
                      />
                    ))}
                  </div>
                </section>
              ) : null}
            </ViewTransition>

            <HandledSection
              stories={handled}
              topics={topics}
              locale={locale}
              timeZone={timeZone}
              onPatch={onRestorePatch}
              onCopyError={onCopyError}
            />

            {!allHandled ? (
              <footer className={styles.endNote}>
                <span>{t("briefing.endNote")}</span> <Link to="/explore">{t("briefing.searchArchives")}</Link>
              </footer>
            ) : null}
          </div>
        </div>
      )}
    </StaleRegion>
  );
}
