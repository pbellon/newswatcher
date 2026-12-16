import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { api, errorMessage } from "../api/client";
import type { Importance, Story } from "../api/types";
import { useApp } from "../app/AppContext";
import { Button } from "../components/Button";
import { IconChevronRight, IconSearch } from "../components/Icons";
import { PageHeader } from "../components/PageHeader";
import { EmptyState, ErrorBanner, LoadingRegion, StorySkeleton } from "../components/States";
import { StoryCard } from "../components/StoryCard";
import { useToast } from "../components/Toast";
import { TopicFilter } from "../components/TopicFilter";
import { useAsync } from "../hooks/useAsync";
import { useStoryActions } from "../hooks/useStoryActions";
import { useSearchInput, useUrlParams } from "../hooks/useUrlState";
import { formatLongDate, formatNumber } from "../lib/format";
import styles from "./ExplorePage.module.css";

const PAGE_SIZE = 50;

const IMPORTANCE_OPTIONS: { id: Importance | ""; label: string }[] = [
  { id: "", label: "Toutes" },
  { id: "top", label: "L'essentiel" },
  { id: "standard", label: "À lire" },
  { id: "brief", label: "En bref" },
];

function parseImportance(v: string): Importance | "" {
  return v === "top" || v === "standard" || v === "brief" ? v : "";
}

/** Recherche dans les archives : tous les sujets générés, édition par édition. */
export function ExplorePage() {
  const { domain } = useApp();
  const { notify } = useToast();
  const { get, set, clear } = useUrlParams();

  const topic = get("topic");
  const importance = parseImportance(get("importance"));
  const from = get("from");
  const to = get("to");
  const qParam = get("q");
  const [qInput, setQInput] = useSearchInput("q", qParam, (v) => set({ q: v }));

  const query = useMemo(
    () => ({ domain: domain.id, topic, importance, from, to, q: qParam }),
    [domain.id, topic, importance, from, to, qParam],
  );
  const queryKey = JSON.stringify(query);

  const first = useAsync((signal) => api.stories({ ...query, limit: PAGE_SIZE, offset: 0 }, signal), [queryKey], {
    keepPrevious: true,
  });

  const [stories, setStories] = useState<Story[]>([]);
  const [total, setTotal] = useState(0);
  const [loadingMore, setLoadingMore] = useState(false);

  useEffect(() => {
    if (first.data) {
      setStories(first.data.stories ?? []);
      setTotal(first.data.total ?? 0);
    }
  }, [first.data]);

  const updateStories = useCallback((fn: (s: Story[]) => Story[]) => setStories(fn), []);
  const patchStory = useStoryActions(updateStories);

  const loadMore = async () => {
    setLoadingMore(true);
    try {
      const res = await api.stories({ ...query, limit: PAGE_SIZE, offset: stories.length });
      setStories((prev) => {
        const seen = new Set(prev.map((s) => s.id));
        return [...prev, ...(res.stories ?? []).filter((s) => !seen.has(s.id))];
      });
      setTotal(res.total ?? total);
    } catch (err) {
      notify(`Chargement impossible : ${errorMessage(err)}`, "error");
    } finally {
      setLoadingMore(false);
    }
  };

  // Regroupement par édition (l'API trie déjà par date décroissante).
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

  const hasFilters = !!(topic || importance || from || to || qParam);
  const reset = () => {
    setQInput("");
    clear();
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Archives"
        title="Recherche dans la veille"
        subtitle="Tous les sujets des éditions passées, cherchables par titre, résumé, tag ou site source. Pour retrouver une actu, la relire ou la garder pour plus tard."
      />

      <div className={styles.filters} role="search">
        <label className={styles.searchField}>
          <IconSearch size={16} className={styles.searchIcon} />
          <span className="visually-hidden">Rechercher dans les archives</span>
          <input
            type="search"
            className={styles.input}
            placeholder="Rechercher un sujet, un tag, un site source…"
            value={qInput}
            onChange={(e) => setQInput(e.target.value)}
          />
        </label>

        <div className={styles.filterRow}>
          <TopicFilter value={topic} onChange={(t) => set({ topic: t })} />
          <div className={styles.segmented} role="group" aria-label="Filtrer par rubrique">
            {IMPORTANCE_OPTIONS.map((o) => (
              <button
                key={o.id || "all"}
                type="button"
                className={`${styles.segment} ${importance === o.id ? styles.segmentActive : ""}`}
                aria-pressed={importance === o.id}
                onClick={() => set({ importance: o.id })}
              >
                {o.label}
              </button>
            ))}
          </div>
        </div>

        <div className={`${styles.filterRow} ${styles.summaryRow}`}>
          <div className={styles.period} role="group" aria-label="Période">
            <label className={styles.field}>
              <span className={styles.fieldLabel}>Du</span>
              <input type="date" className={styles.date} value={from} max={to || undefined} onChange={(e) => set({ from: e.target.value })} />
            </label>
            <label className={styles.field}>
              <span className={styles.fieldLabel}>Au</span>
              <input type="date" className={styles.date} value={to} min={from || undefined} onChange={(e) => set({ to: e.target.value })} />
            </label>
          </div>
          <div className={styles.summary}>
            {first.data ? (
              <span className={styles.total} aria-live="polite">
                {formatNumber(total)} sujet{total > 1 ? "s" : ""}
              </span>
            ) : null}
            {hasFilters ? (
              <Button variant="ghost" size="sm" onClick={reset}>
                Réinitialiser
              </Button>
            ) : null}
          </div>
        </div>
      </div>

      {first.error ? (
        <ErrorBanner error={first.error} onRetry={first.reload} title="Impossible de charger les archives" />
      ) : first.loading && !first.data ? (
        <LoadingRegion label="Recherche en cours…">
          <StorySkeleton />
          <StorySkeleton />
          <StorySkeleton />
        </LoadingRegion>
      ) : stories.length === 0 ? (
        <EmptyState
          title={hasFilters ? "Aucun sujet trouvé" : "Les archives sont vides"}
          icon={<IconSearch size={22} />}
          action={
            hasFilters ? (
              <Button variant="secondary" onClick={reset}>
                Effacer les filtres
              </Button>
            ) : undefined
          }
        >
          {hasFilters
            ? "Rien ne correspond à cette recherche. Essaie un autre mot-clé, un site source, ou élargis la période."
            : "Les sujets apparaîtront ici dès la première édition générée."}
        </EmptyState>
      ) : (
        <div className={`${styles.results} ${first.loading ? styles.stale : ""}`} aria-busy={first.loading}>
          {groups.map((g) => (
            <section key={g.day || "inconnu"} className={styles.group} aria-labelledby={`jour-${g.day}`}>
              <div className={styles.dayHeading}>
                <h2 id={`jour-${g.day}`} className={styles.dayTitle}>
                  {g.day ? formatLongDate(g.day) : "Date inconnue"}
                </h2>
                <span className={styles.dayMeta}>
                  <span className={styles.dayCount}>
                    {g.stories.length} sujet{g.stories.length > 1 ? "s" : ""}
                  </span>
                  {g.day ? (
                    <Link to={`/editions/${g.day}`} className={styles.dayLink}>
                      Voir l'édition
                      <IconChevronRight size={13} />
                    </Link>
                  ) : null}
                </span>
              </div>
              <div>
                {g.stories.map((s) => (
                  <StoryCard key={s.id} story={s} variant="search" onPatch={patchStory} />
                ))}
              </div>
            </section>
          ))}

          <div className={styles.more}>
            <span className={styles.moreCount}>
              {formatNumber(stories.length)} sur {formatNumber(total)}
            </span>
            {stories.length < total ? (
              <Button variant="secondary" onClick={loadMore} disabled={loadingMore}>
                {loadingMore ? "Chargement…" : "Charger plus"}
              </Button>
            ) : null}
          </div>
        </div>
      )}
    </div>
  );
}
