import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Story, Topic } from "../api/types";
import { findTopicName } from "../lib/stories";
import { IconChevronDown } from "./Icons";
import { StoryCard } from "./StoryCard";
import type { StoryPatchFn } from "./StoryCard";
import styles from "./HandledSection.module.css";

function handledAt(s: Story): number {
  const ts = s.read_at || s.dismissed_at;
  return ts ? new Date(ts).getTime() : 0;
}

export interface HandledSectionProps {
  stories: Story[];
  topics: Topic[];
  locale?: string;
  timeZone?: string;
  onPatch: StoryPatchFn;
  onCopyError?: () => void;
  defaultOpen?: boolean;
}

/**
 * Collapsible "Read or dismissed" section at the bottom of the briefing.
 * Collapsed by default; stories are ordered most recently handled first.
 */
export function HandledSection({
  stories,
  topics,
  locale = "en-US",
  timeZone = "UTC",
  onPatch,
  onCopyError,
  defaultOpen = false,
}: HandledSectionProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(defaultOpen);
  const panelId = useId();
  if (stories.length === 0) return null;

  const sorted = [...stories].sort((a, b) => handledAt(b) - handledAt(a) || a.rank - b.rank);
  const readCount = stories.filter((s) => !!s.read_at).length;
  const dismissedCount = stories.filter((s) => !!s.dismissed_at).length;
  const summary = [
    readCount > 0 ? t("counts.read", { count: readCount }) : "",
    dismissedCount > 0 ? t("counts.dismissed", { count: dismissedCount }) : "",
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <section className={`${styles.section} ${open ? styles.open : ""}`} aria-labelledby={`${panelId}-title`}>
      <h2 className={styles.heading} id={`${panelId}-title`}>
        <button
          type="button"
          className={styles.toggle}
          aria-expanded={open}
          aria-controls={panelId}
          onClick={() => setOpen(!open)}
        >
          <IconChevronDown size={15} className={styles.chevron} />
          <span className={styles.label}>{t("briefing.sections.handled")}</span>
          <span className={styles.count}>{stories.length}</span>
          <span className={styles.summary}>{summary}</span>
        </button>
      </h2>
      <div className={styles.disclosure} data-open={open}>
        <div className={styles.inner} id={panelId} inert={!open}>
          <div className={styles.list}>
            {sorted.map((s) => (
              <StoryCard
                key={s.id}
                story={s}
                variant="handled"
                topicLabel={findTopicName(topics, s.topic)}
                locale={locale}
                timeZone={timeZone}
                onPatch={onPatch}
                onCopyError={onCopyError}
              />
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
