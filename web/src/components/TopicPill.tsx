import { topicShortLabel, useApp } from "../app/AppContext";
import styles from "./TopicPill.module.css";

const KNOWN = new Set(["ia", "dev", "secu"]);

export function topicClass(id: string): string {
  return KNOWN.has(id) ? styles[id] : styles.other;
}

export function TopicPill({ topic, size = "md" }: { topic: string; size?: "sm" | "md" }) {
  const { topicName } = useApp();
  const name = topicName(topic);
  return (
    <span className={`${styles.pill} ${topicClass(topic)} ${size === "sm" ? styles.sm : ""}`} title={name}>
      <span className={styles.dot} aria-hidden="true" />
      {topicShortLabel(topic, name)}
    </span>
  );
}
