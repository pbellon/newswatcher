import { useTranslation } from "react-i18next";
import type { Run } from "../api/types";
import {
  dayKeyInTimeZone,
  formatCompact,
  formatDateTime,
  formatDuration,
  formatNumber,
  formatRelative,
  hourInTimeZone,
} from "../lib/format";
import { IconAlert } from "./Icons";
import { LoadingRegion, Skeleton } from "./States";
import styles from "./RunsView.module.css";

const KNOWN_STATUS_KEYS = {
  ok: "runs.status.ok",
  partial: "runs.status.partial",
  error: "runs.status.error",
  running: "runs.status.running",
} as const;

type KnownStatus = keyof typeof KNOWN_STATUS_KEYS;

function isKnownStatus(status: string): status is KnownStatus {
  return Object.prototype.hasOwnProperty.call(KNOWN_STATUS_KEYS, status);
}

export function RunStatusBadge({ status }: { status: string }) {
  const { t } = useTranslation();
  const cls = styles[`status_${status}`] ?? styles.status_unknown;
  const label = isKnownStatus(status) ? t(KNOWN_STATUS_KEYS[status]) : status;
  return (
    <span className={`${styles.badge} ${cls}`}>
      <span className={styles.badgeDot} aria-hidden="true" />
      {label}
    </span>
  );
}

export function runDurationMs(run: Run): number | null {
  if (run.duration_ms !== null && run.duration_ms !== undefined) return run.duration_ms;
  if (run.finished_at) {
    const d = new Date(run.finished_at).getTime() - new Date(run.started_at).getTime();
    return Number.isFinite(d) ? d : null;
  }
  return null;
}

/** Returns true when it is past 08:00 in the configured timezone and no run has executed today. */
export function isMorningRunMissing(latest: Run | undefined, timeZone: string, now = new Date()): boolean {
  const today = dayKeyInTimeZone(now.toISOString(), timeZone);
  const hour = hourInTimeZone(now, timeZone);
  if (hour < 8) return false;
  return !latest || dayKeyInTimeZone(latest.started_at, timeZone) !== today;
}

export function RunsSkeleton() {
  const { t } = useTranslation();
  return (
    <LoadingRegion label={t("runs.loading")}>
      <div className={styles.summary}>
        <Skeleton width="8rem" height="1rem" />
        <Skeleton width="60%" height="1.8rem" />
        <Skeleton width="100%" height="3rem" />
      </div>
    </LoadingRegion>
  );
}

export interface RunsOverviewProps {
  latest: Run;
  missingToday: boolean;
  locale: string;
  timeZone: string;
}

/** Summary card for the most recent collection run plus an optional missing-run warning. */
export function RunsOverview({ latest, missingToday, locale, timeZone }: RunsOverviewProps) {
  const { t } = useTranslation();
  const usage = latest.token_usage;
  const stats: { label: string; value: string; hint?: string }[] = [
    { label: t("runs.latest.duration"), value: formatDuration(runDurationMs(latest), locale) },
    { label: t("runs.latest.stories"), value: formatNumber(latest.stories_created, locale) },
    { label: t("runs.latest.sources"), value: formatNumber(latest.items_fetched, locale) },
    { label: t("runs.latest.searches"), value: usage ? formatNumber(usage.search_queries, locale) : "—" },
    {
      label: t("runs.latest.tokens"),
      value: usage ? formatCompact(usage.total_tokens, locale) : "—",
      hint: usage
        ? t("runs.latest.tokenBreakdown", {
            prompt: formatCompact(usage.prompt_tokens, locale),
            candidate: formatCompact(usage.candidate_tokens, locale),
            thought: formatCompact(usage.thought_tokens, locale),
          })
        : undefined,
    },
  ];

  return (
    <>
      {missingToday ? (
        <div className={styles.warning} role="note">
          <IconAlert size={16} />
          <span>{t("runs.missingToday")}</span>
        </div>
      ) : null}

      <section className={`${styles.summary} ${styles[`summary_${latest.status}`] ?? ""}`} aria-labelledby="latest-run">
        <div className={styles.summaryHead}>
          <div>
            <h2 id="latest-run" className={styles.summaryLabel}>
              {t("runs.latest.heading")}
            </h2>
            <p className={styles.summaryWhen}>
              {formatDateTime(latest.started_at, locale, timeZone)}
              <span className={styles.summaryRel}> · {formatRelative(latest.started_at, locale)}</span>
            </p>
          </div>
          <RunStatusBadge status={latest.status} />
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
          {t("runs.latest.model")} <code>{latest.model_used || "—"}</code>
        </p>
        {latest.error_text ? <pre className={styles.errorText}>{latest.error_text}</pre> : null}
      </section>
    </>
  );
}
