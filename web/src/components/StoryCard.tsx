import { useId, useState } from "react";
import { api, errorMessage } from "../api/client";
import type { RawItem, Story, StoryStatePatch } from "../api/types";
import { formatDayTime, formatMediumDate, hostname } from "../lib/format";
import { sourceTitleOrFallback } from "../lib/titles";
import { Button } from "./Button";
import { CopyMarkdownButton } from "./CopyMarkdownButton";
import { IconBookmark, IconCheck, IconChevronDown, IconExternal, IconEyeOff, IconUndo } from "./Icons";
import { SourceChips, SourceDomains } from "./SourceList";
import { TopicPill } from "./TopicPill";
import styles from "./StoryCard.module.css";

/**
 * top / standard / brief : flux actif du briefing · handled : « Déjà lu ou ignoré »
 * memory : /memory · search : archives /explore.
 */
export type StoryVariant = "top" | "standard" | "brief" | "memory" | "handled" | "search";

export type StoryPatchFn = (story: Story, patch: StoryStatePatch, options?: { silent?: boolean }) => Promise<boolean>;

interface StoryCardProps {
  story: Story;
  variant?: StoryVariant;
  onPatch: StoryPatchFn;
  /** Rang affiché pour L'essentiel (1, 2, 3). */
  rank?: number;
  defaultOpen?: boolean;
}

export function StoryCard({ story, variant = "standard", onPatch, rank, defaultOpen = false }: StoryCardProps) {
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
      // Chaque dépliage alimente « Déjà consultés » (/memory).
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
        {open ? "Replier" : "Lire la suite"}
      </Button>
      <span className={styles.spacer} />
      {variant === "handled" ? (
        <Button
          variant="toggle"
          size="sm"
          compactLabel={!isCompact}
          icon={<IconUndo size={14} />}
          onClick={restore}
          title="Remettre ce sujet dans le briefing (non lu)"
        >
          Restaurer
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
          title={isRead ? "Marquer comme non lu" : "Marquer comme lu"}
        >
          Lu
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
          title={isDismissed ? "Ne plus ignorer" : "Ignorer ce sujet (sans le marquer lu)"}
        >
          Ignorer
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
        title={isSaved ? "Retirer de « À creuser »" : "Garder pour plus tard (« À creuser »)"}
      >
        À creuser
      </Button>
      {open || variant === "memory" ? <CopyMarkdownButton story={story} compact /> : null}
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
          <TopicPill topic={story.topic} size={isCompact ? "sm" : "md"} />
          {variant === "handled" ? (
            <span className={`${styles.statusTag} ${isDismissed ? styles.statusDismissed : ""}`}>
              {isDismissed ? "Ignoré" : "Lu"}
            </span>
          ) : null}
          {variant === "memory" && story.edition_date ? (
            <span className={styles.date}>{formatMediumDate(story.edition_date)}</span>
          ) : null}
          {variant === "search" && story.importance === "top" ? (
            <span className={styles.essentialBadge} title="Faisait partie de L'essentiel de son édition">
              L'essentiel
            </span>
          ) : null}
          <SourceDomains sources={story.sources} max={isCompact ? 1 : 2} />
          {isSaved ? (
            <span className={styles.flag} title="Dans « À creuser »">
              <IconBookmark size={12} filled />
              <span className="visually-hidden">À creuser</span>
            </span>
          ) : null}
          {variant !== "handled" && isRead ? <span className={styles.readFlag}>Lu</span> : null}
          {variant !== "handled" && isDismissed ? <span className={styles.readFlag}>Ignoré</span> : null}
        </div>

        <h3 className={styles.title} id={titleId}>
          <button type="button" className={styles.titleButton} onClick={toggle} aria-expanded={open} aria-controls={bodyId}>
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
                <aside className={styles.callout} aria-label="Pourquoi ça compte">
                  <span className={styles.calloutLabel}>Pourquoi ça compte</span>
                  <p>{story.why_it_matters}</p>
                </aside>
              ) : null}

              {story.tags && story.tags.length > 0 ? (
                <ul className={styles.tags} aria-label="Tags">
                  {story.tags.map((t) => (
                    <li key={t} className={styles.tag}>
                      #{t}
                    </li>
                  ))}
                </ul>
              ) : null}

              <SourceChips sources={story.sources} />

              {open && story.raw_item_ids && story.raw_item_ids.length > 0 ? (
                <RawItemsDisclosure storyId={story.id} count={story.raw_item_ids.length} />
              ) : null}

              {story.last_viewed_at ? (
                <p className={styles.viewedAt}>Consulté pour la dernière fois le {formatDayTime(story.last_viewed_at)}</p>
              ) : null}
            </div>
          </div>
        </div>

        {actions}
      </div>
    </article>
  );
}

/** Sources brutes collectées pour ce sujet (chargées à la demande). */
function RawItemsDisclosure({ storyId, count }: { storyId: number; count: number }) {
  const [state, setState] = useState<"idle" | "loading" | "done" | "error">("idle");
  const [items, setItems] = useState<RawItem[]>([]);
  const [error, setError] = useState<string>("");

  const load = async () => {
    if (state === "done") {
      setState("idle");
      return;
    }
    setState("loading");
    try {
      const res = await api.story(storyId);
      setItems(res.raw_items ?? []);
      setState("done");
    } catch (err) {
      setError(errorMessage(err));
      setState("error");
    }
  };

  return (
    <div className={styles.raw}>
      <button type="button" className={styles.rawToggle} onClick={load} aria-expanded={state === "done"} disabled={state === "loading"}>
        <IconChevronDown size={13} className={styles.rawChevron} data-open={state === "done"} />
        {state === "loading"
          ? "Chargement des sources collectées…"
          : state === "done"
            ? "Masquer les sources collectées"
            : `Voir les ${count} source${count > 1 ? "s" : ""} collectée${count > 1 ? "s" : ""}`}
      </button>
      {state === "error" ? <p className={styles.rawError}>{error}</p> : null}
      {state === "done" ? (
        items.length === 0 ? (
          <p className={styles.rawEmpty}>Aucune source brute associée.</p>
        ) : (
          <ul className={styles.rawList}>
            {items.map((it) => {
              const url = it.canonical_url || it.url;
              return (
                <li key={it.id}>
                  <a href={url} target="_blank" rel="noopener noreferrer" className={styles.rawLink}>
                    <span className={styles.rawDomain}>{it.source_name || hostname(url)}</span>
                    <span className={styles.rawTitle}>{sourceTitleOrFallback(it.title, url)}</span>
                    <IconExternal size={12} />
                  </a>
                </li>
              );
            })}
          </ul>
        )
      ) : null}
    </div>
  );
}
