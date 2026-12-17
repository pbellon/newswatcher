import type { ReactNode } from "react";
import styles from "./PageHeader.module.css";

export function PageHeader({
  eyebrow,
  title,
  subtitle,
  aside,
}: {
  eyebrow?: ReactNode;
  title: ReactNode;
  subtitle?: ReactNode;
  aside?: ReactNode;
}) {
  return (
    <header className={styles.header}>
      <div className={styles.text}>
        {eyebrow ? <p className={styles.eyebrow}>{eyebrow}</p> : null}
        <h1 className={styles.title}>{title}</h1>
        {subtitle ? <p className={styles.subtitle}>{subtitle}</p> : null}
      </div>
      {aside ? <div className={styles.aside}>{aside}</div> : null}
    </header>
  );
}

export function SectionHeading({
  title,
  count,
  hint,
  id,
}: {
  title: string;
  count?: number;
  hint?: ReactNode;
  id?: string;
}) {
  return (
    <div className={styles.section}>
      <h2 className={styles.sectionTitle} id={id}>
        {title}
        {count !== undefined ? <span className={styles.sectionCount}>{count}</span> : null}
      </h2>
      {hint ? <span className={styles.sectionHint}>{hint}</span> : null}
    </div>
  );
}
