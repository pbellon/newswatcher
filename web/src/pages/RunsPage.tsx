import { Fragment, useState } from "react";
import { api } from "../api/client";
import type { Run } from "../api/types";
import { useApp } from "../app/AppContext";
import { Button } from "../components/Button";
import { IconAlert, IconChevronDown, IconRefresh } from "../components/Icons";
import { PageHeader } from "../components/PageHeader";
import { EmptyState, ErrorBanner, LoadingRegion, Skeleton } from "../components/States";
import { useAsync } from "../hooks/useAsync";
import { formatCompact, formatDateTime, formatDayTime, formatDuration, formatNumber, formatRelative, parisDayKey } from "../lib/format";
import styles from "./RunsPage.module.css";

const STATUS_LABEL: Record<string, string> = {
  ok: "OK",
  partial: "Partiel",
  error: "Erreur",
  running: "En cours",
};

function StatusBadge({ status }: { status: string }) {
  const cls = styles[`status_${status}`] ?? styles.status_unknown;
  return (
    <span className={`${styles.badge} ${cls}`}>
      <span className={styles.badgeDot} aria-hidden="true" />
      {STATUS_LABEL[status] ?? status}
    </span>
  );
}

function runDuration(run: Run): number | null {
  if (run.duration_ms !== null && run.duration_ms !== undefined) return run.duration_ms;
  if (run.finished_at) {
    const d = new Date(run.finished_at).getTime() - new Date(run.started_at).getTime();
    return Number.isFinite(d) ? d : null;
  }
  return null;
}

/** Le run de ce matin manque-t-il ? (après 07h30 heure de Paris) */
function isMorningRunMissing(latest: Run | undefined): boolean {
  const now = new Date();
  const today = parisDayKey(now.toISOString());
  const hour = Number(new Intl.DateTimeFormat("fr-FR", { hour: "numeric", hourCycle: "h23", timeZone: "Europe/Paris" }).format(now));
  if (hour < 8) return false;
  return !latest || parisDayKey(latest.started_at) !== today;
}

export function RunsPage() {
  const { domain } = useApp();
  const runs = useAsync((signal) => api.runs(domain.id, 30, signal), [domain.id], { keepPrevious: true });
  const [openId, setOpenId] = useState<number | null>(null);

  const list = runs.data?.runs ?? [];
  const latest = list[0];
  const missing = runs.data ? isMorningRunMissing(latest) : false;

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Santé"
        title="Runs de collecte"
        subtitle="Le run quotidien tourne à 07h00 (Europe/Paris). Un coup d'œil suffit pour vérifier que tout s'est bien passé."
        aside={
          <Button variant="secondary" size="sm" icon={<IconRefresh size={14} />} onClick={runs.reload} disabled={runs.loading}>
            Actualiser
          </Button>
        }
      />

      {runs.error ? (
        <ErrorBanner error={runs.error} onRetry={runs.reload} title="Impossible de charger les runs" />
      ) : runs.loading && !runs.data ? (
        <LoadingRegion label="Chargement des runs…">
          <div className={styles.summary}>
            <Skeleton width="8rem" height="1rem" />
            <Skeleton width="60%" height="1.8rem" />
            <Skeleton width="100%" height="3rem" />
          </div>
        </LoadingRegion>
      ) : list.length === 0 ? (
        <EmptyState title="Aucun run enregistré">
          Le premier run apparaîtra ici après 07h00, ou dès que tu lances <code>newswatcher run</code> à la main.
        </EmptyState>
      ) : (
        <>
          {missing ? (
            <div className={styles.warning} role="note">
              <IconAlert size={16} />
              <span>Aucun run aujourd'hui pour l'instant : le timer de 07h00 n'a peut-être pas tourné.</span>
            </div>
          ) : null}

          {latest ? <LatestRun run={latest} /> : null}

          <section className={styles.history} aria-labelledby="historique">
            <h2 id="historique" className={styles.historyTitle}>
              Historique <span className={styles.historyCount}>{list.length}</span>
            </h2>
            <div className={styles.tableWrap}>
              <table className={styles.table}>
                <thead>
                  <tr>
                    <th scope="col">Démarré</th>
                    <th scope="col">Statut</th>
                    <th scope="col" className={styles.num}>Durée</th>
                    <th scope="col" className={styles.num}>Sujets</th>
                    <th scope="col" className={styles.num}>Sources</th>
                    <th scope="col">Modèle</th>
                    <th scope="col" className={styles.num}>Tokens</th>
                    <th scope="col" className={styles.num}>Recherches</th>
                    <th scope="col">
                      <span className="visually-hidden">Détails</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {list.map((run) => {
                    const open = openId === run.id;
                    const hasError = !!run.error_text;
                    return (
                      <Fragment key={run.id}>
                        <tr className={`${styles.row} ${open ? styles.rowOpen : ""}`}>
                          <td className={styles.when}>
                            <time dateTime={run.started_at} title={formatDateTime(run.started_at)}>
                              {formatDayTime(run.started_at)}
                            </time>
                          </td>
                          <td>
                            <StatusBadge status={run.status} />
                          </td>
                          <td className={styles.num}>{formatDuration(runDuration(run))}</td>
                          <td className={styles.num}>{formatNumber(run.stories_created)}</td>
                          <td className={styles.num}>{formatNumber(run.items_fetched)}</td>
                          <td className={styles.model}>{run.model_used || "—"}</td>
                          <td className={styles.num} title={run.token_usage ? tokenTitle(run) : undefined}>
                            {run.token_usage ? formatCompact(run.token_usage.total_tokens) : "—"}
                          </td>
                          <td className={styles.num}>{run.token_usage ? formatNumber(run.token_usage.search_queries) : "—"}</td>
                          <td className={styles.actionCell}>
                            {hasError ? (
                              <button
                                type="button"
                                className={styles.detailToggle}
                                aria-expanded={open}
                                aria-controls={`run-error-${run.id}`}
                                onClick={() => setOpenId(open ? null : run.id)}
                              >
                                Erreur
                                <IconChevronDown size={13} className={open ? styles.chevronOpen : styles.chevron} />
                              </button>
                            ) : null}
                          </td>
                        </tr>
                        {hasError && open ? (
                          <tr className={styles.errorRow} id={`run-error-${run.id}`}>
                            <td colSpan={9}>
                              <pre className={styles.errorText}>{run.error_text}</pre>
                            </td>
                          </tr>
                        ) : null}
                      </Fragment>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}
    </div>
  );
}

function tokenTitle(run: Run): string {
  const t = run.token_usage;
  if (!t) return "";
  return `Prompt : ${formatNumber(t.prompt_tokens)} · Réponse : ${formatNumber(t.candidate_tokens)} · Raisonnement : ${formatNumber(t.thought_tokens)}`;
}

function LatestRun({ run }: { run: Run }) {
  const t = run.token_usage;
  const stats: { label: string; value: string; hint?: string }[] = [
    { label: "Durée", value: formatDuration(runDuration(run)) },
    { label: "Sujets créés", value: formatNumber(run.stories_created) },
    { label: "Sources collectées", value: formatNumber(run.items_fetched) },
    { label: "Recherches web", value: t ? formatNumber(t.search_queries) : "—" },
    {
      label: "Tokens",
      value: t ? formatCompact(t.total_tokens) : "—",
      hint: t ? `${formatCompact(t.prompt_tokens)} prompt · ${formatCompact(t.candidate_tokens)} réponse · ${formatCompact(t.thought_tokens)} raisonnement` : undefined,
    },
  ];

  return (
    <section className={`${styles.summary} ${styles[`summary_${run.status}`] ?? ""}`} aria-labelledby="dernier-run">
      <div className={styles.summaryHead}>
        <div>
          <h2 id="dernier-run" className={styles.summaryLabel}>
            Dernier run
          </h2>
          <p className={styles.summaryWhen}>
            {formatDateTime(run.started_at)}
            <span className={styles.summaryRel}> · {formatRelative(run.started_at)}</span>
          </p>
        </div>
        <StatusBadge status={run.status} />
      </div>
      <dl className={styles.stats}>
        {stats.map((s) => (
          <div key={s.label} className={styles.stat}>
            <dt>{s.label}</dt>
            <dd title={s.hint}>{s.value}</dd>
          </div>
        ))}
      </dl>
      <p className={styles.model}>
        Modèle : <code>{run.model_used || "—"}</code>
      </p>
      {run.error_text ? <pre className={styles.errorText}>{run.error_text}</pre> : null}
    </section>
  );
}
