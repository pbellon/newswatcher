import { topicShortLabel, useApp } from "../app/AppContext";
import styles from "./TopicFilter.module.css";

interface TopicFilterProps {
  value: string;
  onChange: (topic: string) => void;
  counts?: Record<string, number>;
  label?: string;
}

/** Pastilles de filtre par thème (Tous / IA / Dev / Sécu), alimentées par /api/meta. */
export function TopicFilter({ value, onChange, counts, label = "Filtrer par thème" }: TopicFilterProps) {
  const { topics } = useApp();
  const total = counts ? Object.values(counts).reduce((a, b) => a + b, 0) : undefined;

  const options = [
    { id: "", label: "Tous", count: total, cls: styles.all },
    ...topics.map((t) => ({ id: t.id, label: topicShortLabel(t.id, t.name), count: counts?.[t.id], cls: styles[t.id] ?? styles.other, title: t.name })),
  ];

  return (
    <div className={styles.group} role="group" aria-label={label}>
      {options.map((o) => {
        const active = value === o.id;
        return (
          <button
            key={o.id || "all"}
            type="button"
            className={`${styles.pill} ${o.cls} ${active ? styles.active : ""}`}
            aria-pressed={active}
            title={"title" in o ? o.title : undefined}
            onClick={() => onChange(o.id)}
          >
            {o.id ? <span className={styles.dot} aria-hidden="true" /> : null}
            <span>{o.label}</span>
            {o.count !== undefined ? <span className={styles.count}>{o.count}</span> : null}
          </button>
        );
      })}
    </div>
  );
}
