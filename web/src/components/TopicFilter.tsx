import { useTranslation } from "react-i18next";
import type { Topic } from "../api/types";
import { topicShortLabel } from "../lib/stories";
import styles from "./TopicFilter.module.css";

export interface TopicFilterProps {
  topics: Topic[];
  value: string;
  onChange: (topic: string) => void;
  counts?: Record<string, number>;
  label?: string;
}

/** Topic filter pills (All / AI / Dev / Sec) driven purely by props. */
export function TopicFilter({ topics, value, onChange, counts, label }: TopicFilterProps) {
  const { t } = useTranslation();
  const total = counts ? Object.values(counts).reduce((a, b) => a + b, 0) : undefined;

  const options = [
    { id: "", label: t("topics.all"), count: total, cls: styles.all, title: undefined as string | undefined },
    ...topics.map((topic) => ({
      id: topic.id,
      label: topicShortLabel(topic.id, topic.name, t),
      count: counts?.[topic.id],
      cls: styles[topic.id] ?? styles.other,
      title: topic.name,
    })),
  ];

  return (
    <fieldset className={styles.group}>
      <legend className="visually-hidden">{label ?? t("topics.filterLabel")}</legend>
      {options.map((o) => {
        const active = value === o.id;
        return (
          <button
            key={o.id || "all"}
            type="button"
            className={`${styles.pill} ${o.cls} ${active ? styles.active : ""}`}
            aria-pressed={active}
            title={o.title}
            onClick={() => onChange(o.id)}
          >
            {o.id ? <span className={styles.dot} aria-hidden="true" /> : null}
            <span>{o.label}</span>
            {o.count !== undefined ? <span className={styles.count}>{o.count}</span> : null}
          </button>
        );
      })}
    </fieldset>
  );
}
