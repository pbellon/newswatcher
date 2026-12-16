import { useId, useState } from "react";
import type { Story } from "../api/types";
import { IconChevronDown } from "./Icons";
import { StoryCard } from "./StoryCard";
import type { StoryPatchFn } from "./StoryCard";
import styles from "./HandledSection.module.css";

function handledAt(s: Story): number {
  const ts = s.read_at || s.dismissed_at;
  return ts ? new Date(ts).getTime() : 0;
}

/**
 * « Déjà lu ou ignoré » : les sujets traités sortent du flux actif et se
 * rangent ici, repliés par défaut, du plus récemment traité au plus ancien.
 */
export function HandledSection({
  stories,
  onPatch,
  defaultOpen = false,
}: {
  stories: Story[];
  onPatch: StoryPatchFn;
  defaultOpen?: boolean;
}) {
  const [open, setOpen] = useState(defaultOpen);
  const panelId = useId();
  if (stories.length === 0) return null;

  const sorted = [...stories].sort((a, b) => handledAt(b) - handledAt(a) || a.rank - b.rank);
  const readCount = stories.filter((s) => !!s.read_at).length;
  const dismissedCount = stories.filter((s) => !!s.dismissed_at).length;
  const summary = [
    readCount > 0 ? `${readCount} lu${readCount > 1 ? "s" : ""}` : "",
    dismissedCount > 0 ? `${dismissedCount} ignoré${dismissedCount > 1 ? "s" : ""}` : "",
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <section className={`${styles.section} ${open ? styles.open : ""}`} aria-labelledby={`${panelId}-title`}>
      <h2 className={styles.heading} id={`${panelId}-title`}>
        <button type="button" className={styles.toggle} aria-expanded={open} aria-controls={panelId} onClick={() => setOpen(!open)}>
          <IconChevronDown size={15} className={styles.chevron} />
          <span className={styles.label}>Déjà lu ou ignoré</span>
          <span className={styles.count}>{stories.length}</span>
          <span className={styles.summary}>{summary}</span>
        </button>
      </h2>
      <div className={styles.disclosure} data-open={open}>
        <div className={styles.inner} id={panelId} inert={!open}>
          <div className={styles.list}>
            {sorted.map((s) => (
              <StoryCard key={s.id} story={s} variant="handled" onPatch={onPatch} />
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
