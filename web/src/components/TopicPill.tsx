import { useTranslation } from "react-i18next";
import { topicShortLabel } from "../lib/stories";
import styles from "./TopicPill.module.css";

const KNOWN = new Set(["ia", "dev", "sys", "secu"]);

function topicClass(id: string): string {
  return KNOWN.has(id) ? styles[id] : styles.other;
}

export function TopicPill({
  topic,
  topicName,
  size = "md",
}: {
  topic: string;
  topicName?: string;
  size?: "sm" | "md";
}) {
  const { t } = useTranslation();
  const label = topicShortLabel(topic, topicName, t);
  return (
    <span
      className={`${styles.pill} ${topicClass(topic)} ${size === "sm" ? styles.sm : ""}`}
      title={topicName ?? label}
    >
      <span className={styles.dot} aria-hidden="true" />
      {label}
    </span>
  );
}
