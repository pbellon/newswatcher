// Locale- and timezone-aware date, time, duration, and number formatters.

const DEFAULT_LOCALE = "en-US";
const DEFAULT_TIMEZONE = "UTC";

const dtfCache = new Map<string, Intl.DateTimeFormat>();
const nfCache = new Map<string, Intl.NumberFormat>();
const rtfCache = new Map<string, Intl.RelativeTimeFormat>();

function getDateTimeFormat(locale: string, options: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const key = `${locale}|${JSON.stringify(options)}`;
  let fmt = dtfCache.get(key);
  if (!fmt) {
    try {
      fmt = new Intl.DateTimeFormat(locale, options);
    } catch {
      fmt = new Intl.DateTimeFormat(DEFAULT_LOCALE, { ...options, timeZone: DEFAULT_TIMEZONE });
    }
    dtfCache.set(key, fmt);
  }
  return fmt;
}

function getNumberFormat(locale: string, options?: Intl.NumberFormatOptions): Intl.NumberFormat {
  const key = `${locale}|${JSON.stringify(options ?? {})}`;
  let fmt = nfCache.get(key);
  if (!fmt) {
    fmt = new Intl.NumberFormat(locale, options);
    nfCache.set(key, fmt);
  }
  return fmt;
}

function getRelativeTimeFormat(locale: string): Intl.RelativeTimeFormat {
  let fmt = rtfCache.get(locale);
  if (!fmt) {
    fmt = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
    rtfCache.set(locale, fmt);
  }
  return fmt;
}

function capitalize(s: string, locale: string): string {
  return s ? s.charAt(0).toLocaleUpperCase(locale) + s.slice(1) : s;
}

/** Parses a calendar date (`YYYY-MM-DD`) at UTC noon to avoid timezone drift. */
function parseDay(date: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(date);
  if (!m) return null;
  const year = Number(m[1]);
  const month = Number(m[2]);
  const day = Number(m[3]);
  const d = new Date(Date.UTC(year, month - 1, day, 12));
  if (d.getUTCFullYear() !== year || d.getUTCMonth() !== month - 1 || d.getUTCDate() !== day) {
    return null;
  }
  return d;
}

function parseTs(ts: string | null | undefined): Date | null {
  if (!ts) return null;
  const d = new Date(ts);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** Long calendar date (e.g. "Wednesday, December 16, 2026" / "Mercredi 16 décembre 2026"). */
export function formatLongDate(date: string | null | undefined, locale = DEFAULT_LOCALE): string {
  if (!date) return "";
  const d = parseDay(date);
  if (!d) return date;
  const formatted = getDateTimeFormat(locale, {
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
    timeZone: "UTC",
  }).format(d);
  return capitalize(formatted, locale);
}

/** Short calendar date (e.g. "Wed, Dec 16" / "mer. 16 déc."). */
export function formatShortDate(date: string | null | undefined, locale = DEFAULT_LOCALE): string {
  if (!date) return "";
  const d = parseDay(date);
  if (!d) return date;
  return getDateTimeFormat(locale, {
    weekday: "short",
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  }).format(d);
}

/** Medium calendar date (e.g. "December 16, 2026" / "16 décembre 2026"). */
export function formatMediumDate(date: string | null | undefined, locale = DEFAULT_LOCALE): string {
  if (!date) return "";
  const d = parseDay(date);
  if (!d) return date;
  return getDateTimeFormat(locale, {
    day: "numeric",
    month: "long",
    year: "numeric",
    timeZone: "UTC",
  }).format(d);
}

/** Date and time in the configured instance timezone. */
export function formatDateTime(
  ts: string | null | undefined,
  locale = DEFAULT_LOCALE,
  timeZone = DEFAULT_TIMEZONE,
): string {
  const d = parseTs(ts);
  if (!d) return "—";
  return getDateTimeFormat(locale, {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    timeZone,
  }).format(d);
}

/** Weekday, short date, and time in the configured instance timezone. */
export function formatDayTime(
  ts: string | null | undefined,
  locale = DEFAULT_LOCALE,
  timeZone = DEFAULT_TIMEZONE,
): string {
  const d = parseTs(ts);
  if (!d) return "—";
  return getDateTimeFormat(locale, {
    weekday: "short",
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
    timeZone,
  }).format(d);
}

/** Clock time (`HH:MM`) in the configured instance timezone. */
export function formatTime(
  ts: string | null | undefined,
  locale = DEFAULT_LOCALE,
  timeZone = DEFAULT_TIMEZONE,
): string {
  const d = parseTs(ts);
  if (!d) return "—";
  return getDateTimeFormat(locale, {
    hour: "2-digit",
    minute: "2-digit",
    timeZone,
  }).format(d);
}

/** Calendar day (`YYYY-MM-DD`) of a timestamp in the given timezone. */
export function dayKeyInTimeZone(ts: string | null | undefined, timeZone = DEFAULT_TIMEZONE): string {
  const d = parseTs(ts);
  if (!d) return "";
  return getDateTimeFormat("en-CA", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    timeZone,
  }).format(d);
}

/** Local 24-hour clock hour (0–23) of a date in the given timezone. */
export function hourInTimeZone(date: Date, timeZone = DEFAULT_TIMEZONE): number {
  const raw = getDateTimeFormat("en-US", {
    hour: "numeric",
    hourCycle: "h23",
    timeZone,
  }).format(date);
  return Number(raw);
}

/** Locale-native relative time (e.g. "3 hours ago", "yesterday", "il y a 3 heures"). */
export function formatRelative(ts: string | null | undefined, locale = DEFAULT_LOCALE, now = Date.now()): string {
  const d = parseTs(ts);
  if (!d) return "";
  const rtf = getRelativeTimeFormat(locale);
  const diffSec = Math.round((d.getTime() - now) / 1000);
  const abs = Math.abs(diffSec);
  if (abs < 60) return rtf.format(0, "second");
  if (abs < 3600) return rtf.format(Math.round(diffSec / 60), "minute");
  if (abs < 86400) return rtf.format(Math.round(diffSec / 3600), "hour");
  if (abs < 86400 * 30) return rtf.format(Math.round(diffSec / 86400), "day");
  if (abs < 86400 * 365) return rtf.format(Math.round(diffSec / (86400 * 30)), "month");
  return rtf.format(Math.round(diffSec / (86400 * 365)), "year");
}

export function formatNumber(n: number | null | undefined, locale = DEFAULT_LOCALE): string {
  return n === null || n === undefined ? "—" : getNumberFormat(locale).format(n);
}

export function formatCompact(n: number | null | undefined, locale = DEFAULT_LOCALE): string {
  return n === null || n === undefined
    ? "—"
    : getNumberFormat(locale, { notation: "compact", maximumFractionDigits: 1 }).format(n);
}

/** Human-readable duration (e.g. "850 ms", "42 s", "1 min 23 s", "2 h 5 min"). */
export function formatDuration(ms: number | null | undefined, locale = DEFAULT_LOCALE): string {
  if (ms === null || ms === undefined || ms < 0) return "—";
  if (ms < 1000) return `${formatNumber(Math.round(ms), locale)} ms`;
  const totalSec = Math.round(ms / 1000);
  if (totalSec < 60) return `${formatNumber(totalSec, locale)} s`;
  const min = Math.floor(totalSec / 60);
  const sec = totalSec % 60;
  if (min < 60)
    return sec ? `${formatNumber(min, locale)} min ${formatNumber(sec, locale)} s` : `${formatNumber(min, locale)} min`;
  const h = Math.floor(min / 60);
  return `${formatNumber(h, locale)} h ${formatNumber(min % 60, locale)} min`;
}

/** Readable hostname from a URL (without leading `www.`). */
export function hostname(url: string | null | undefined): string {
  if (!url) return "";
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url;
  }
}
