import { useTranslation } from "react-i18next";
import type { Edition } from "../api/types";
import { formatShortDate } from "../lib/format";
import { Button } from "./Button";
import { IconChevronLeft, IconChevronRight } from "./Icons";
import styles from "./BriefingView.module.css";

export interface EditionNavProps {
  currentEdition: Edition;
  editions: Edition[];
  prevDate: string | null;
  nextDate: string | null;
  locale: string;
  onSelectDate: (date: string) => void;
}

/** Edition date navigation controls (previous/next buttons + dropdown selector). */
export function EditionNav({ currentEdition, editions, prevDate, nextDate, locale, onSelectDate }: EditionNavProps) {
  const { t } = useTranslation();
  const hasCurrent = editions.some((e) => e.date === currentEdition.date);
  const options = hasCurrent ? editions : [currentEdition, ...editions];

  return (
    <div className={styles.dateNav}>
      <Button
        variant="secondary"
        icon={<IconChevronLeft size={16} />}
        aria-label={
          prevDate
            ? t("briefing.prevEditionDate", { date: formatShortDate(prevDate, locale) })
            : t("briefing.noPrevEdition")
        }
        title={t("briefing.prevEdition")}
        disabled={!prevDate}
        onClick={() => prevDate && onSelectDate(prevDate)}
      />
      <label className={styles.selectWrap}>
        <span className="visually-hidden">{t("briefing.selectEdition")}</span>
        <select className={styles.select} value={currentEdition.date} onChange={(e) => onSelectDate(e.target.value)}>
          {options.map((e) => (
            <option key={e.id} value={e.date}>
              {formatShortDate(e.date, locale)}
              {e.unread_count > 0 ? ` · ${t("counts.unread", { count: e.unread_count })}` : ""}
            </option>
          ))}
        </select>
      </label>
      <Button
        variant="secondary"
        icon={<IconChevronRight size={16} />}
        aria-label={
          nextDate
            ? t("briefing.nextEditionDate", { date: formatShortDate(nextDate, locale) })
            : t("briefing.noNextEdition")
        }
        title={t("briefing.nextEdition")}
        disabled={!nextDate}
        onClick={() => nextDate && onSelectDate(nextDate)}
      />
    </div>
  );
}
