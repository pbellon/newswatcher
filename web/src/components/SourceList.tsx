import type { StorySource } from "../api/types";
import { hostname } from "../lib/format";
import { readableSourceTitle } from "../lib/titles";
import { IconExternal } from "./Icons";
import styles from "./SourceList.module.css";

function uniqueDomains(sources: StorySource[]): string[] {
  const seen = new Set<string>();
  for (const s of sources) {
    const d = s.domain || hostname(s.url);
    if (d) seen.add(d);
  }
  return [...seen];
}

/** Domaines sources en ligne discrète (« lemonde.fr · arstechnica.com +2 »). */
export function SourceDomains({ sources, max = 2 }: { sources: StorySource[] | null; max?: number }) {
  const domains = uniqueDomains(sources ?? []);
  if (domains.length === 0) return null;
  const shown = domains.slice(0, max);
  const rest = domains.length - shown.length;
  return (
    <span className={styles.domains} title={domains.join(", ")}>
      {shown.join(" · ")}
      {rest > 0 ? <span className={styles.more}> +{rest}</span> : null}
    </span>
  );
}

/** Puces de sources canoniques cliquables. */
export function SourceChips({ sources, label = "Sources" }: { sources: StorySource[] | null; label?: string }) {
  const list = (sources ?? []).filter((s) => s.url);
  if (list.length === 0) return null;
  return (
    <div className={styles.block}>
      <span className={styles.heading}>{label}</span>
      <ul className={styles.chips}>
        {list.map((s, i) => {
          const domain = s.domain || hostname(s.url);
          const title = readableSourceTitle(s.title, s.url);
          return (
            <li key={`${s.url}-${i}`}>
              <a className={styles.chip} href={s.url} target="_blank" rel="noopener noreferrer" title={title ? `${title} — ${s.url}` : s.url}>
                <span className={styles.chipDomain}>{domain}</span>
                {title ? <span className={styles.chipTitle}>{title}</span> : null}
                <IconExternal size={12} className={styles.chipIcon} />
              </a>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
