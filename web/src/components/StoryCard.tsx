import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Story, StoryStatePatch } from "../api/types";
import { formatDayTime, formatMediumDate } from "../lib/format";
import { Button } from "./Button";
import { CopyMarkdownButton } from "./CopyMarkdownButton";
import { IconBookmark, IconCheck, IconChevronDown, IconEyeOff, IconUndo } from "./Icons";
import { SourceChips, SourceDomains } from "./SourceList";
import { TopicPill } from "./TopicPill";
import styles from "./StoryCard.module.css";

/**
 * - `top` / `standard` / `brief`: active briefing flow
 * - `handled`: "Read or dismissed" section
 * - `memory`: `/memory`
 * - `search`: `/explore` archive
 */
export type StoryVariant = "top" | "standard" | "brief" | "memory" | "handled" | "search";

export type StoryPatchFn = (
  story: Story,
  patch: StoryStatePatch,
  options?: { silent?: boolean },
) => void | Promise<unknown>;

export interface StoryCardProps {
  story: Story;
  variant?: StoryVariant;
  onPatch: StoryPatchFn;
  topicLabel?: string;
  locale?: string;
  timeZone?: string;
  /** Display rank for top stories (1, 2, 3). */
  rank?: number;
  defaultOpen?: boolean;
  onCopyError?: () => void;
}

export function StoryCard({
  story,
  variant = "standard",
  onPatch,
  topicLabel,
  locale = "en-US",
  timeZone = "UTC",
  rank,
  defaultOpen = false,
  onCopyError,
}: StoryCardProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(defaultOpen);
  const bodyId = useId();
  const titleId = useId();
  const isRead = !!story.read_at;
  const isDismissed = !!story.dismissed_at;
  const isSaved = !!story.saved_at;
  const isTriage = variant === "top" || variant === "standard" || variant === "brief";
  const isCompact = variant === "brief" || variant === "handled";

  const toggle = () => {
    if (!open) {
      // Expanding records the story in "Viewed" (/memory).
      void onPatch(story, { viewed: true }, { silent: true });
    }
    setOpen(!open);
  };

  const cls = [
    styles.card,
    isCompact ? styles.compact : "",
    styles[variant],
    (isRead || isDismissed) && variant !== "handled" ? styles.read : "",
    open ? styles.open : "",
  ]
    .filter(Boolean)
    .join(" ");

  const restore = () => {
    const patch: StoryStatePatch = {};
    if (isRead) patch.read = false;
    if (isDismissed) patch.dismissed = false;
    void onPatch(story, patch);
  };

  const actions = (
    <div className={styles.actions}>
      <Button
        variant="ghost"
        size="sm"
        className={styles.expandButton}
        icon={<IconChevronDown size={14} className={styles.chevron} />}
        aria-expanded={open}
        aria-controls={bodyId}
        onClick={toggle}
      >
        {open ? t("story.collapse") : t("story.readMore")}
      </Button>
      <span className={styles.spacer} />
      {variant === "handled" ? (
        <Button
          variant="toggle"
          size="sm"
          compactLabel={false}
          icon={<IconUndo size={14} />}
          onClick={restore}
          title={t("story.restoreTitle")}
        >
          {t("story.restore")}
        </Button>
      ) : (
        <Button
          variant="toggle"
          size="sm"
          tone="success"
          pressed={isRead}
          compactLabel={!isCompact}
          icon={<IconCheck size={14} />}
          onClick={() => onPatch(story, { read: !isRead })}
          title={isRead ? t("story.markUnreadTitle") : t("story.markReadTitle")}
        >
          {t("story.markRead")}
        </Button>
      )}
      {isTriage ? (
        <Button
          variant="toggle"
          size="sm"
          pressed={isDismissed}
          compactLabel={!isCompact}
          icon={<IconEyeOff size={14} />}
          onClick={() => onPatch(story, { dismissed: !isDismissed })}
          title={isDismissed ? t("story.undismissTitle") : t("story.dismissTitle")}
        >
          {t("story.dismiss")}
        </Button>
      ) : null}
      <Button
        variant="toggle"
        size="sm"
        tone="accent"
        pressed={isSaved}
        compactLabel={!isCompact}
        icon={<IconBookmark size={14} filled={isSaved} />}
        onClick={() => onPatch(story, { saved: !isSaved })}
        title={isSaved ? t("story.unsaveTitle") : t("story.saveTitle")}
      >
        {t("story.save")}
      </Button>
      {open || variant === "memory" ? (
        <CopyMarkdownButton story={story} topicLabel={topicLabel} locale={locale} compact onCopyError={onCopyError} />
      ) : null}
    </div>
  );

  return (
    <article className={cls} aria-labelledby={titleId}>
      {variant === "top" && rank !== undefined ? (
        <span className={styles.rank} aria-hidden="true">
          {String(rank).padStart(2, "0")}
        </span>
      ) : null}

      <div className={styles.main}>
        <div className={styles.meta}>
          <TopicPill topic={story.topic} topicName={topicLabel} size={isCompact ? "sm" : "md"} />
          {variant === "handled" ? (
            <span className={`${styles.statusTag} ${isDismissed ? styles.statusDismissed : ""}`}>
              {isDismissed ? t("story.statusDismissed") : t("story.statusRead")}
            </span>
          ) : null}
          {variant === "memory" && story.edition_date ? (
            <span className={styles.date}>{formatMediumDate(story.edition_date, locale)}</span>
          ) : null}
          {variant === "search" && story.importance === "top" ? (
            <span className={styles.essentialBadge} title={t("story.essentialTitle")}>
              {t("story.essentialBadge")}
            </span>
          ) : null}
          <SourceDomains sources={story.sources} max={isCompact ? 1 : 2} />
          {isSaved ? (
            <span className={styles.flag} title={t("story.savedBadge")}>
              <IconBookmark size={12} filled />
              <span className="visually-hidden">{t("story.savedBadge")}</span>
            </span>
          ) : null}
          {variant !== "handled" && isRead ? <span className={styles.readFlag}>{t("story.statusRead")}</span> : null}
          {variant !== "handled" && isDismissed ? (
            <span className={styles.readFlag}>{t("story.statusDismissed")}</span>
          ) : null}
        </div>

        <h3 className={styles.title} id={titleId}>
          <button
            type="button"
            className={styles.titleButton}
            onClick={toggle}
            aria-expanded={open}
            aria-controls={bodyId}
          >
            {story.title}
          </button>
        </h3>

        {story.hook ? <p className={styles.hook}>{story.hook}</p> : null}

        <div className={styles.disclosure} data-open={open}>
          <div className={styles.disclosureInner} id={bodyId} inert={!open}>
            <div className={styles.body}>
              {story.summary ? (
                <div className={styles.summary}>
                  {story.summary
                    .split(/\n{2,}/)
                    .filter(Boolean)
                    .map((p, i) => (
                      <p key={i}>{p}</p>
                    ))}
                </div>
              ) : null}

              {story.why_it_matters ? (
                <aside className={styles.callout} aria-label={t("story.whyItMatters")}>
                  <span className={styles.calloutLabel}>{t("story.whyItMatters")}</span>
                  <p>{story.why_it_matters}</p>
                </aside>
              ) : null}

              {story.tags && story.tags.length > 0 ? (
                <ul className={styles.tags} aria-label={t("story.tags")}>
                  {story.tags.map((tag) => (
                    <li key={tag} className={styles.tag}>
                      #{tag}
                    </li>
                  ))}
                </ul>
              ) : null}

              <SourceChips sources={story.sources} locale={locale} />

              {story.last_viewed_at ? (
                <p className={styles.viewedAt}>
                  {t("story.lastViewed", { when: formatDayTime(story.last_viewed_at, locale, timeZone) })}
                </p>
              ) : null}
            </div>
          </div>
        </div>

        {actions}
      </div>
    </article>
  );
}
