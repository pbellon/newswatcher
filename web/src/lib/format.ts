// Formatage FR (dates, heures, nombres) — fuseau Europe/Paris.

const TZ = "Europe/Paris";

const capitalize = (s: string) => (s ? s.charAt(0).toLocaleUpperCase("fr-FR") + s.slice(1) : s);

/** Parse une date calendaire `YYYY-MM-DD` sans dérive de fuseau. */
function parseDay(date: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(date);
  if (!m) return null;
  return new Date(Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]), 12));
}

const longDayFmt = new Intl.DateTimeFormat("fr-FR", {
  weekday: "long",
  day: "numeric",
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});

const shortDayFmt = new Intl.DateTimeFormat("fr-FR", {
  weekday: "short",
  day: "numeric",
  month: "short",
  timeZone: "UTC",
});

const mediumDayFmt = new Intl.DateTimeFormat("fr-FR", {
  day: "numeric",
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});

/** « Mercredi 16 décembre 2026 » */
export function formatLongDate(date: string | null | undefined): string {
  if (!date) return "";
  const d = parseDay(date);
  return d ? capitalize(longDayFmt.format(d)) : date;
}

/** « mer. 16 déc. » */
export function formatShortDate(date: string | null | undefined): string {
  if (!date) return "";
  const d = parseDay(date);
  return d ? shortDayFmt.format(d) : date;
}

/** « 16 décembre 2026 » */
export function formatMediumDate(date: string | null | undefined): string {
  if (!date) return "";
  const d = parseDay(date);
  return d ? mediumDayFmt.format(d) : date;
}

const dateTimeFmt = new Intl.DateTimeFormat("fr-FR", {
  day: "2-digit",
  month: "short",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  timeZone: TZ,
});

const timeFmt = new Intl.DateTimeFormat("fr-FR", { hour: "2-digit", minute: "2-digit", timeZone: TZ });

const dayTimeFmt = new Intl.DateTimeFormat("fr-FR", {
  weekday: "short",
  day: "numeric",
  month: "short",
  hour: "2-digit",
  minute: "2-digit",
  timeZone: TZ,
});

function parseTs(ts: string | null | undefined): Date | null {
  if (!ts) return null;
  const d = new Date(ts);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** « 16 déc. 2026, 07:02 » (Europe/Paris) */
export function formatDateTime(ts: string | null | undefined): string {
  const d = parseTs(ts);
  return d ? dateTimeFmt.format(d) : "—";
}

/** « mer. 16 déc., 07:02 » (Europe/Paris) */
export function formatDayTime(ts: string | null | undefined): string {
  const d = parseTs(ts);
  return d ? dayTimeFmt.format(d) : "—";
}

/** « 07:02 » (Europe/Paris) */
export function formatTime(ts: string | null | undefined): string {
  const d = parseTs(ts);
  return d ? timeFmt.format(d) : "—";
}

const dayKeyFmt = new Intl.DateTimeFormat("en-CA", { year: "numeric", month: "2-digit", day: "2-digit", timeZone: TZ });

/** Jour calendaire `YYYY-MM-DD` d'un horodatage, à Paris. */
export function parisDayKey(ts: string | null | undefined): string {
  const d = parseTs(ts);
  return d ? dayKeyFmt.format(d) : "";
}

const rtf = new Intl.RelativeTimeFormat("fr-FR", { numeric: "auto" });

/** « il y a 3 heures », « hier »… */
export function formatRelative(ts: string | null | undefined, now = Date.now()): string {
  const d = parseTs(ts);
  if (!d) return "";
  const diffSec = Math.round((d.getTime() - now) / 1000);
  const abs = Math.abs(diffSec);
  if (abs < 60) return "à l'instant";
  if (abs < 3600) return rtf.format(Math.round(diffSec / 60), "minute");
  if (abs < 86400) return rtf.format(Math.round(diffSec / 3600), "hour");
  if (abs < 86400 * 30) return rtf.format(Math.round(diffSec / 86400), "day");
  if (abs < 86400 * 365) return rtf.format(Math.round(diffSec / (86400 * 30)), "month");
  return rtf.format(Math.round(diffSec / (86400 * 365)), "year");
}

const numberFmt = new Intl.NumberFormat("fr-FR");
const compactFmt = new Intl.NumberFormat("fr-FR", { notation: "compact", maximumFractionDigits: 1 });

export function formatNumber(n: number | null | undefined): string {
  return n === null || n === undefined ? "—" : numberFmt.format(n);
}

export function formatCompact(n: number | null | undefined): string {
  return n === null || n === undefined ? "—" : compactFmt.format(n);
}

/** « 1 min 23 s », « 850 ms » */
export function formatDuration(ms: number | null | undefined): string {
  if (ms === null || ms === undefined || ms < 0) return "—";
  if (ms < 1000) return `${Math.round(ms)} ms`;
  const totalSec = Math.round(ms / 1000);
  if (totalSec < 60) return `${totalSec} s`;
  const min = Math.floor(totalSec / 60);
  const sec = totalSec % 60;
  if (min < 60) return sec ? `${min} min ${sec} s` : `${min} min`;
  const h = Math.floor(min / 60);
  return `${h} h ${min % 60} min`;
}

/** Pluriel FR simple : plural(3, "sujet") → « 3 sujets ». */
export function plural(n: number, singular: string, pluralForm?: string): string {
  return `${formatNumber(n)} ${n > 1 ? (pluralForm ?? `${singular}s`) : singular}`;
}

/** Domaine lisible d'une URL (sans www.). */
export function hostname(url: string | null | undefined): string {
  if (!url) return "";
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url;
  }
}
