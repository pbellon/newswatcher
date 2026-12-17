import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { Importance, Topic } from "../api/types";
import { Button } from "./Button";
import { IconSearch } from "./Icons";
import { TopicFilter } from "./TopicFilter";
import styles from "./ExploreView.module.css";

const IMPORTANCE_OPTIONS: {
  id: Importance | "";
  labelKey:
    | "explore.importance.all"
    | "explore.importance.top"
    | "explore.importance.standard"
    | "explore.importance.brief";
}[] = [
  { id: "", labelKey: "explore.importance.all" },
  { id: "top", labelKey: "explore.importance.top" },
  { id: "standard", labelKey: "explore.importance.standard" },
  { id: "brief", labelKey: "explore.importance.brief" },
];

export interface ExploreFiltersProps {
  topics: Topic[];
  qInput: string;
  topic: string;
  importance: Importance | "";
  from: string;
  to: string;
  hasFilters: boolean;
  countSlot?: ReactNode;
  onQueryChange: (value: string) => void;
  onTopicChange: (value: string) => void;
  onImportanceChange: (value: Importance | "") => void;
  onFromChange: (value: string) => void;
  onToChange: (value: string) => void;
  onReset: () => void;
}

/** Pure filter bar for the story archive search page. */
export function ExploreFilters({
  topics,
  qInput,
  topic,
  importance,
  from,
  to,
  hasFilters,
  countSlot,
  onQueryChange,
  onTopicChange,
  onImportanceChange,
  onFromChange,
  onToChange,
  onReset,
}: ExploreFiltersProps) {
  const { t } = useTranslation();

  return (
    <form className={styles.filters} aria-label={t("explore.searchLabel")} onSubmit={(e) => e.preventDefault()}>
      <label className={styles.searchField}>
        <IconSearch size={16} className={styles.searchIcon} />
        <span className="visually-hidden">{t("explore.searchLabel")}</span>
        <input
          type="search"
          className={styles.input}
          placeholder={t("explore.searchPlaceholder")}
          value={qInput}
          onChange={(e) => onQueryChange(e.target.value)}
        />
      </label>

      <div className={styles.filterRow}>
        <TopicFilter topics={topics} value={topic} onChange={onTopicChange} />
        <fieldset className={styles.segmented}>
          <legend className="visually-hidden">{t("explore.importanceGroup")}</legend>
          {IMPORTANCE_OPTIONS.map((o) => (
            <button
              key={o.id || "all"}
              type="button"
              className={`${styles.segment} ${importance === o.id ? styles.segmentActive : ""}`}
              aria-pressed={importance === o.id}
              onClick={() => onImportanceChange(o.id)}
            >
              {t(o.labelKey)}
            </button>
          ))}
        </fieldset>
      </div>

      <div className={`${styles.filterRow} ${styles.summaryRow}`}>
        <fieldset className={styles.period}>
          <legend className="visually-hidden">{t("explore.periodGroup")}</legend>
          <label className={styles.field}>
            <span className={styles.fieldLabel}>{t("explore.from")}</span>
            <input
              type="date"
              className={styles.date}
              value={from}
              max={to || undefined}
              onChange={(e) => onFromChange(e.target.value)}
            />
          </label>
          <label className={styles.field}>
            <span className={styles.fieldLabel}>{t("explore.to")}</span>
            <input
              type="date"
              className={styles.date}
              value={to}
              min={from || undefined}
              onChange={(e) => onToChange(e.target.value)}
            />
          </label>
        </fieldset>
        <div className={styles.summary}>
          {countSlot}
          {hasFilters ? (
            <Button variant="ghost" size="sm" onClick={onReset}>
              {t("app.reset")}
            </Button>
          ) : null}
        </div>
      </div>
    </form>
  );
}
