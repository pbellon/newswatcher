import { Fragment, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Run } from "../api/types";
import { formatCompact, formatDateTime, formatDayTime, formatDuration, formatNumber } from "../lib/format";
import { IconChevronDown } from "./Icons";
import { RunStatusBadge, runDurationMs } from "./RunsOverview";
import styles from "./RunsView.module.css";

export interface RunsTableProps {
  runs: Run[];
  locale: string;
  timeZone: string;
}

/** Collection run history table with expandable error details. */
export function RunsTable({ runs, locale, timeZone }: RunsTableProps) {
  const { t } = useTranslation();
  const [openId, setOpenId] = useState<number | null>(null);

  return (
    <section className={styles.history} aria-labelledby="runs-history">
      <h2 id="runs-history" className={styles.historyTitle}>
        {t("runs.history.heading")} <span className={styles.historyCount}>{runs.length}</span>
      </h2>
      <div className={styles.tableWrap}>
        <table className={styles.table}>
          <thead>
            <tr>
              <th scope="col">{t("runs.table.started")}</th>
              <th scope="col">{t("runs.table.status")}</th>
              <th scope="col" className={styles.num}>
                {t("runs.table.duration")}
              </th>
              <th scope="col" className={styles.num}>
                {t("runs.table.stories")}
              </th>
              <th scope="col" className={styles.num}>
                {t("runs.table.sources")}
              </th>
              <th scope="col">{t("runs.table.model")}</th>
              <th scope="col" className={styles.num}>
                {t("runs.table.tokens")}
              </th>
              <th scope="col" className={styles.num}>
                {t("runs.table.searches")}
              </th>
              <th scope="col">
                <span className="visually-hidden">{t("runs.table.details")}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {runs.map((run) => {
              const open = openId === run.id;
              const hasError = !!run.error_text;
              const usage = run.token_usage;
              return (
                <Fragment key={run.id}>
                  <tr className={`${styles.row} ${open ? styles.rowOpen : ""}`}>
                    <td className={styles.when}>
                      <time dateTime={run.started_at} title={formatDateTime(run.started_at, locale, timeZone)}>
                        {formatDayTime(run.started_at, locale, timeZone)}
                      </time>
                    </td>
                    <td>
                      <RunStatusBadge status={run.status} />
                    </td>
                    <td className={styles.num}>{formatDuration(runDurationMs(run), locale)}</td>
                    <td className={styles.num}>{formatNumber(run.stories_created, locale)}</td>
                    <td className={styles.num}>{formatNumber(run.items_fetched, locale)}</td>
                    <td className={styles.model}>{run.model_used || "—"}</td>
                    <td
                      className={styles.num}
                      title={
                        usage
                          ? t("runs.latest.tokenBreakdown", {
                              prompt: formatNumber(usage.prompt_tokens, locale),
                              candidate: formatNumber(usage.candidate_tokens, locale),
                              thought: formatNumber(usage.thought_tokens, locale),
                            })
                          : undefined
                      }
                    >
                      {usage ? formatCompact(usage.total_tokens, locale) : "—"}
                    </td>
                    <td className={styles.num}>{usage ? formatNumber(usage.search_queries, locale) : "—"}</td>
                    <td className={styles.actionCell}>
                      {hasError ? (
                        <button
                          type="button"
                          className={styles.detailToggle}
                          aria-expanded={open}
                          aria-controls={`run-error-${run.id}`}
                          onClick={() => setOpenId(open ? null : run.id)}
                        >
                          {t("runs.table.errorButton")}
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
  );
}
