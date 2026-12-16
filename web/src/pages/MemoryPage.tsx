import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { KeyboardEvent } from "react";
import { api, errorMessage } from "../api/client";
import type { Story, StoryStatePatch } from "../api/types";
import { useApp } from "../app/AppContext";
import { Button } from "../components/Button";
import { IconBookmark, IconCheck, IconCopy, IconSearch } from "../components/Icons";
import { PageHeader } from "../components/PageHeader";
import { EmptyState, ErrorBanner, LoadingRegion, StorySkeleton } from "../components/States";
import { StoryCard } from "../components/StoryCard";
import { useToast } from "../components/Toast";
import { TopicFilter } from "../components/TopicFilter";
import { useAsync } from "../hooks/useAsync";
import { useStoryActions } from "../hooks/useStoryActions";
import { useSearchInput, useUrlParams } from "../hooks/useUrlState";
import { copyText } from "../lib/clipboard";
import { formatNumber } from "../lib/format";
import { storyToMarkdown } from "../lib/markdown";
import styles from "./MemoryPage.module.css";

type Tab = "saved" | "viewed";
const PAGE_SIZE = 50;

const TABS: { id: Tab; label: string; hint: string }[] = [
  { id: "saved", label: "À creuser", hint: "Les sujets mis de côté pour approfondir, écrire ou partager." },
  { id: "viewed", label: "Déjà consultés", hint: "Tout ce que tu as déplié, du plus récent au plus ancien." },
];

export function MemoryPage() {
  const { domain, topicName } = useApp();
  const { notify } = useToast();
  const { get, set, clear } = useUrlParams();

  const tab: Tab = get("tab") === "viewed" ? "viewed" : "saved";
  const topic = get("topic");
  const qParam = get("q");
  const [qInput, setQInput] = useSearchInput("q", qParam, (v) => set({ q: v }));

  const query = useMemo(
    () => ({
      domain: domain.id,
      saved: tab === "saved" ? true : undefined,
      viewed: tab === "viewed" ? true : undefined,
      topic,
      q: qParam,
    }),
    [domain.id, tab, topic, qParam],
  );
  const queryKey = JSON.stringify(query);

  const list = useAsync((signal) => api.stories({ ...query, limit: PAGE_SIZE, offset: 0 }, signal), [queryKey], {
    keepPrevious: true,
  });
  const [stories, setStories] = useState<Story[]>([]);
  const [total, setTotal] = useState(0);
  const [loadingMore, setLoadingMore] = useState(false);

  useEffect(() => {
    if (list.data) {
      setStories(list.data.stories ?? []);
      setTotal(list.data.total ?? 0);
    }
  }, [list.data]);

  // Compteurs des onglets (sans filtre), rafraîchis après chaque action.
  const counts = useAsync(
    async (signal) => {
      const [saved, viewed] = await Promise.all([
        api.stories({ domain: domain.id, saved: true, limit: 1 }, signal),
        api.stories({ domain: domain.id, viewed: true, limit: 1 }, signal),
      ]);
      return { saved: saved.total, viewed: viewed.total } as Record<Tab, number>;
    },
    [domain.id],
    { keepPrevious: true },
  );
  const reloadCounts = counts.reload;

  const updateStories = useCallback((fn: (s: Story[]) => Story[]) => setStories(fn), []);
  const basePatch = useStoryActions(updateStories);
  const patchStory = useCallback(
    async (story: Story, patch: StoryStatePatch, options?: { silent?: boolean }) => {
      const ok = await basePatch(story, patch, options);
      if (ok && (patch.saved !== undefined || patch.viewed)) reloadCounts();
      return ok;
    },
    [basePatch, reloadCounts],
  );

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

  // Copie groupée (Obsidian).
  const [copiedAll, setCopiedAll] = useState(false);
  const copiedTimer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(copiedTimer.current), []);
  const copyAll = async () => {
    const md = stories.map((s) => storyToMarkdown(s, topicName(s.topic))).join("\n---\n\n");
    if (await copyText(md)) {
      setCopiedAll(true);
      window.clearTimeout(copiedTimer.current);
      copiedTimer.current = window.setTimeout(() => setCopiedAll(false), 2000);
    } else {
      notify("Copie impossible : le navigateur a refusé l'accès au presse-papiers.", "error");
    }
  };

  // Onglets accessibles (flèches gauche/droite).
  const tabRefs = useRef<Record<Tab, HTMLButtonElement | null>>({ saved: null, viewed: null });
  const selectTab = (t: Tab) => set({ tab: t === "saved" ? null : t });
  const onTabKey = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight" && e.key !== "Home" && e.key !== "End") return;
    e.preventDefault();
    const idx = TABS.findIndex((t) => t.id === tab);
    let nextIdx = idx;
    if (e.key === "ArrowRight") nextIdx = (idx + 1) % TABS.length;
    if (e.key === "ArrowLeft") nextIdx = (idx - 1 + TABS.length) % TABS.length;
    if (e.key === "Home") nextIdx = 0;
    if (e.key === "End") nextIdx = TABS.length - 1;
    const next = TABS[nextIdx].id;
    selectTab(next);
    tabRefs.current[next]?.focus();
  };

  const hasFilters = !!(topic || qParam);
  const activeTab = TABS.find((t) => t.id === tab) ?? TABS[0];
  const showSkeleton = list.loading && !list.data;

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Mémoire"
        title="Ce que tu as gardé"
        subtitle="Retrouver un sujet repéré, le reprendre dans tes notes, ou l'approfondir pour écrire."
      />

      <div className={styles.tabs} role="tablist" aria-label="Mémoire">
        {TABS.map((t) => (
          <button
            key={t.id}
            ref={(el) => {
              tabRefs.current[t.id] = el;
            }}
            type="button"
            role="tab"
            id={`tab-${t.id}`}
            aria-selected={tab === t.id}
            aria-controls="memory-panel"
            tabIndex={tab === t.id ? 0 : -1}
            className={`${styles.tab} ${tab === t.id ? styles.tabActive : ""}`}
            onClick={() => selectTab(t.id)}
            onKeyDown={onTabKey}
          >
            {t.id === "saved" ? <IconBookmark size={15} filled={tab === t.id} /> : <IconCheck size={15} />}
            {t.label}
            {counts.data ? <span className={styles.tabCount}>{formatNumber(counts.data[t.id])}</span> : null}
          </button>
        ))}
      </div>

      <div id="memory-panel" role="tabpanel" aria-labelledby={`tab-${tab}`} className={styles.panel}>
        <p className={styles.hint}>{activeTab.hint}</p>

        <div className={styles.toolbar} role="search">
          <label className={styles.searchField}>
            <IconSearch size={16} className={styles.searchIcon} />
            <span className="visually-hidden">Rechercher dans la mémoire</span>
            <input
              type="search"
              className={styles.input}
              placeholder="Rechercher un sujet, un tag…"
              value={qInput}
              onChange={(e) => setQInput(e.target.value)}
            />
          </label>
          <TopicFilter value={topic} onChange={(t) => set({ topic: t })} />
          {tab === "saved" && stories.length > 0 ? (
            <Button
              variant="toggle"
              tone="success"
              pressed={copiedAll}
              aria-pressed={undefined}
              icon={copiedAll ? <IconCheck size={15} /> : <IconCopy size={15} />}
              onClick={copyAll}
              className={styles.copyAll}
              title="Copier tous les sujets affichés en Markdown"
            >
              {copiedAll ? "Copié ✓" : `Tout copier (${stories.length})`}
            </Button>
          ) : null}
        </div>

        {list.error ? (
          <ErrorBanner error={list.error} onRetry={list.reload} title="Impossible de charger la mémoire" />
        ) : showSkeleton ? (
          <LoadingRegion>
            <div className={styles.list}>
              <StorySkeleton />
              <StorySkeleton />
              <StorySkeleton />
            </div>
          </LoadingRegion>
        ) : stories.length === 0 ? (
          hasFilters ? (
            <EmptyState
              title="Aucun résultat"
              icon={<IconSearch size={22} />}
              action={
                <Button
                  variant="secondary"
                  onClick={() => {
                    setQInput("");
                    clear(["tab"]);
                  }}
                >
                  Effacer les filtres
                </Button>
              }
            >
              Rien ne correspond à cette recherche dans « {activeTab.label} ».
            </EmptyState>
          ) : tab === "saved" ? (
            <EmptyState title="Rien à creuser pour l'instant" icon={<IconBookmark size={22} />}>
              Dans le briefing, utilise <strong>À creuser</strong> sur un sujet pour le retrouver ici et le copier en Markdown
              vers tes notes.
            </EmptyState>
          ) : (
            <EmptyState title="Aucun sujet consulté" icon={<IconCheck size={22} />}>
              Les sujets que tu déplies dans le briefing apparaîtront ici automatiquement.
            </EmptyState>
          )
        ) : (
          <>
            <div className={`${styles.list} ${list.loading ? styles.stale : ""}`} aria-busy={list.loading}>
              {stories.map((s) => (
                <StoryCard key={s.id} story={s} variant="memory" onPatch={patchStory} />
              ))}
            </div>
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
          </>
        )}
      </div>
    </div>
  );
}
