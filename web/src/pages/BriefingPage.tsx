import { useCallback, useMemo, useRef, useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { ApiError, api, errorMessage } from "../api/client";
import type { EditionDetail, Story, StoryStatePatch } from "../api/types";
import { useApp } from "../app/AppContext";
import { Button } from "../components/Button";
import { HandledSection } from "../components/HandledSection";
import { IconAlert, IconCheck, IconCheckAll, IconChevronLeft, IconChevronRight, IconSparkle } from "../components/Icons";
import { PageHeader, SectionHeading } from "../components/PageHeader";
import { EmptyState, ErrorBanner, LoadingRegion, Skeleton, StorySkeleton } from "../components/States";
import { StoryCard } from "../components/StoryCard";
import type { StoryPatchFn } from "../components/StoryCard";
import { useToast } from "../components/Toast";
import { TopicFilter } from "../components/TopicFilter";
import { useAsync } from "../hooks/useAsync";
import { isActiveStory, useStoryActions } from "../hooks/useStoryActions";
import { formatLongDate, formatShortDate, formatTime, plural } from "../lib/format";
import styles from "./BriefingPage.module.css";

export function BriefingPage() {
  const { date } = useParams<{ date: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const navigate = useNavigate();
  const { domain, refreshStatus } = useApp();
  const { notify } = useToast();
  const topic = searchParams.get("topic") ?? "";

  const detail = useAsync<EditionDetail>(
    (signal) => (date ? api.edition(date, domain.id, signal) : api.latestEdition(domain.id, signal)),
    [date, domain.id],
  );
  const editions = useAsync((signal) => api.editions(domain.id, 30, signal), [domain.id], { keepPrevious: true });

  const { setData } = detail;
  const updateStories = useCallback(
    (fn: (stories: Story[]) => Story[]) => setData((d) => (d ? { ...d, stories: fn(d.stories ?? []) } : d)),
    [setData],
  );
  const patchStory = useStoryActions(updateStories);

  const stories = detail.data?.stories ?? [];
  const edition = detail.data?.edition;
  const storiesRef = useRef(stories);
  storiesRef.current = stories;

  // Flux actif (ni lu, ni ignoré) vs sujets traités, rangés en bas de page.
  const { top, standard, brief, counts, unread, restCount, handled } = useMemo(() => {
    const byRank = (a: Story, b: Story) => a.rank - b.rank;
    const active = stories.filter(isActiveStory);
    const top = active.filter((s) => s.importance === "top").sort(byRank);
    const rest = active.filter((s) => s.importance !== "top");
    const counts: Record<string, number> = {};
    for (const s of rest) counts[s.topic] = (counts[s.topic] ?? 0) + 1;
    const match = (s: Story) => !topic || s.topic === topic;
    return {
      top,
      standard: rest.filter((s) => s.importance === "standard" && match(s)).sort(byRank),
      brief: rest.filter((s) => s.importance === "brief" && match(s)).sort(byRank),
      counts,
      unread: active.length,
      restCount: rest.length,
      handled: stories.filter((s) => !isActiveStory(s)),
    };
  }, [stories, topic]);

  // Lu / Ignorer depuis le flux actif : le sujet glisse dans « Déjà lu ou
  // ignoré » ; un toast discret permet d'annuler.
  const triage = useCallback<StoryPatchFn>(
    async (story, patch, options) => {
      const wasActive = isActiveStory(story);
      const ok = await patchStory(story, patch, options);
      if (ok && wasActive && (patch.read === true || patch.dismissed === true)) {
        const undo: StoryStatePatch = patch.read ? { read: false } : { dismissed: false };
        const short = story.title.length > 52 ? `${story.title.slice(0, 50).trimEnd()}…` : story.title;
        notify(`${patch.read ? "Lu" : "Ignoré"} : « ${short} »`, "info", {
          key: "triage",
          action: {
            label: "Annuler",
            onClick: () => {
              const current = storiesRef.current.find((s) => s.id === story.id) ?? story;
              void patchStory(current, undo);
            },
          },
        });
      }
      return ok;
    },
    [patchStory, notify],
  );

  const [marking, setMarking] = useState(false);

  const setTopic = (t: string) => {
    const next = new URLSearchParams(searchParams);
    if (t) next.set("topic", t);
    else next.delete("topic");
    setSearchParams(next, { replace: true });
  };

  const goToDate = (d: string | null | undefined) => {
    if (!d) return;
    const qs = searchParams.toString();
    navigate(`/editions/${d}${qs ? `?${qs}` : ""}`);
  };

  const markAll = async (read: boolean) => {
    if (!edition) return;
    const snapshot = detail.data;
    const now = new Date().toISOString();
    setMarking(true);
    setData((d) =>
      d
        ? {
            ...d,
            edition: { ...d.edition, read_at: read ? now : null, unread_count: read ? 0 : d.stories.length },
            // read:true marque lus les sujets actifs (les ignorés le restent) ;
            // read:false remet toute l'édition à traiter (lus et ignorés).
            stories: d.stories.map((s) =>
              read
                ? s.dismissed_at
                  ? s
                  : { ...s, read_at: s.read_at ?? now }
                : { ...s, read_at: null, dismissed_at: null },
            ),
          }
        : d,
    );
    try {
      const res = await api.markEditionRead(edition.id, read);
      setData((d) => (d ? { ...d, edition: { ...d.edition, read_at: res.read_at, unread_count: res.unread_count } } : d));
      notify(read ? "Édition marquée comme lue." : "Édition remise à lire.", "success", { key: "triage" });
      editions.reload();
    } catch (err) {
      setData(snapshot);
      notify(`Impossible de mettre à jour l'édition : ${errorMessage(err)}`, "error");
    } finally {
      setMarking(false);
      refreshStatus();
    }
  };

  // ----- Chargement -----
  if (detail.loading && !detail.data) {
    return (
      <LoadingRegion label="Chargement de l'édition…">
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

  // ----- Erreurs / état vide -----
  if (detail.error) {
    if (detail.error instanceof ApiError && detail.error.isNotFound) {
      return (
        <div className={styles.page}>
          {date ? (
            <EmptyState
              title={`Pas d'édition le ${formatLongDate(date).toLocaleLowerCase("fr-FR")}`}
              action={
                <Link to="/" className={styles.linkButton}>
                  Revenir à la dernière édition
                </Link>
              }
            >
              Aucun briefing n'a été généré pour cette date.
            </EmptyState>
          ) : (
            <EmptyState title="Aucune édition pour l'instant" icon={<IconSparkle size={22} />}>
              <p>
                Le premier briefing apparaîtra ici après le prochain run de 07h00. Pour en générer un tout de suite, lance{" "}
                <code>newswatcher run</code> sur le serveur.
              </p>
            </EmptyState>
          )}
        </div>
      );
    }
    return (
      <div className={styles.page}>
        <ErrorBanner error={detail.error} onRetry={detail.reload} title="Impossible de charger l'édition" />
      </div>
    );
  }

  if (!detail.data || !edition) return null;

  const editionList = editions.data?.editions ?? [];
  const hasCurrentInList = editionList.some((e) => e.date === edition.date);
  const selectOptions = hasCurrentInList ? editionList : [edition, ...editionList];
  const total = stories.length;
  const progress = total > 0 ? Math.round(((total - unread) / total) * 100) : 0;
  const allHandled = total > 0 && unread === 0;
  const filteredEmpty = !!topic && restCount > 0 && standard.length === 0 && brief.length === 0;
  const archiveLink = <Link to="/explore">Rechercher dans les archives</Link>;

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={
          <>
            <span>Édition du matin</span>
            <span className={styles.dotSep} aria-hidden="true" />
            <span className={styles.eyebrowMuted}>{domain.name}</span>
          </>
        }
        title={formatLongDate(edition.date)}
        subtitle={
          <span className={styles.subtitle}>
            <span>Générée à {formatTime(edition.generated_at)}</span>
            <span aria-hidden="true">·</span>
            <span>{plural(total, "sujet")}</span>
            <span aria-hidden="true">·</span>
            {unread > 0 ? (
              <span className={styles.unread}>{plural(unread, "non lu", "non lus")}</span>
            ) : (
              <span className={styles.allRead}>Tout est traité</span>
            )}
          </span>
        }
        aside={
          <div className={styles.toolbar}>
            <div className={styles.dateNav}>
              <Button
                variant="secondary"
                icon={<IconChevronLeft size={16} />}
                aria-label={detail.data.prev_date ? `Édition précédente (${formatShortDate(detail.data.prev_date)})` : "Pas d'édition précédente"}
                title="Édition précédente"
                disabled={!detail.data.prev_date}
                onClick={() => goToDate(detail.data?.prev_date)}
              />
              <label className={styles.selectWrap}>
                <span className="visually-hidden">Choisir une édition</span>
                <select className={styles.select} value={edition.date} onChange={(e) => goToDate(e.target.value)}>
                  {selectOptions.map((e) => (
                    <option key={e.id} value={e.date}>
                      {formatShortDate(e.date)}
                      {e.unread_count > 0 ? ` · ${e.unread_count} non lu${e.unread_count > 1 ? "s" : ""}` : ""}
                    </option>
                  ))}
                </select>
              </label>
              <Button
                variant="secondary"
                icon={<IconChevronRight size={16} />}
                aria-label={detail.data.next_date ? `Édition suivante (${formatShortDate(detail.data.next_date)})` : "Pas d'édition suivante"}
                title="Édition suivante"
                disabled={!detail.data.next_date}
                onClick={() => goToDate(detail.data?.next_date)}
              />
            </div>
            {unread > 0 ? (
              <Button variant="primary" icon={<IconCheckAll size={16} />} onClick={() => markAll(true)} disabled={marking}>
                Tout marquer lu
              </Button>
            ) : total > 0 ? (
              <Button variant="ghost" onClick={() => markAll(false)} disabled={marking} title="Remettre tous les sujets (lus et ignorés) dans le briefing">
                Tout restaurer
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
            {edition.status === "partial"
              ? "Édition partielle : une partie de la collecte a échoué."
              : "Cette édition a rencontré une erreur lors de sa génération."}{" "}
            <Link to="/runs">Voir les runs</Link>
          </span>
        </div>
      ) : null}

      {total === 0 ? (
        <EmptyState title="Édition vide">Le run de ce jour n'a produit aucun sujet.</EmptyState>
      ) : (
        <div className={styles.layout}>
          <div className={styles.column}>
            {allHandled ? (
              <div className={styles.done} role="status">
                <span className={styles.doneIcon} aria-hidden="true">
                  <IconCheck size={22} />
                </span>
                <h2 className={styles.doneTitle}>Tout est traité pour aujourd'hui</h2>
                <p className={styles.doneText}>
                  {plural(total, "sujet")} parcouru{total > 1 ? "s" : ""}. Envie de prolonger ? {archiveLink}, ou retrouve
                  tes sujets gardés dans la <Link to="/memory">Mémoire</Link>.
                </p>
              </div>
            ) : null}

            {top.length > 0 ? (
              <section className={styles.section} aria-labelledby="essentiel">
                <SectionHeading id="essentiel" title="L'essentiel" hint="Les sujets à ne pas manquer" />
                <div className={styles.topGrid}>
                  {top.map((s) => (
                    <StoryCard key={s.id} story={s} variant="top" rank={s.rank} onPatch={triage} />
                  ))}
                </div>
              </section>
            ) : null}

            {restCount > 0 || topic ? (
              <div className={styles.filterBar}>
                <TopicFilter value={topic} onChange={setTopic} counts={counts} />
              </div>
            ) : null}

            {filteredEmpty ? (
              <p className={styles.filterEmpty}>
                Plus rien à lire pour ce thème dans cette édition.{" "}
                <button type="button" className={styles.inlineLink} onClick={() => setTopic("")}>
                  Afficher tous les thèmes
                </button>
              </p>
            ) : null}

            {standard.length > 0 ? (
              <section className={styles.section} aria-labelledby="a-lire">
                <SectionHeading id="a-lire" title="À lire" count={standard.length} />
                <div>
                  {standard.map((s) => (
                    <StoryCard key={s.id} story={s} variant="standard" onPatch={triage} />
                  ))}
                </div>
              </section>
            ) : null}

            {brief.length > 0 ? (
              <section className={styles.section} aria-labelledby="en-bref">
                <SectionHeading id="en-bref" title="En bref" count={brief.length} hint="Cliquer sur un titre pour déplier" />
                <div>
                  {brief.map((s) => (
                    <StoryCard key={s.id} story={s} variant="brief" onPatch={triage} />
                  ))}
                </div>
              </section>
            ) : null}

            <HandledSection stories={handled} onPatch={patchStory} />

            {!allHandled ? (
              <footer className={styles.endNote}>
                <span>Fin de l'édition.</span> {archiveLink}
              </footer>
            ) : null}
          </div>
        </div>
      )}
    </div>
  );
}
