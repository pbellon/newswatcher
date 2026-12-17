import { describe, expect, it } from "vitest";
import {
  dayKeyInTimeZone,
  formatCompact,
  formatDateTime,
  formatDayTime,
  formatDuration,
  formatLongDate,
  formatMediumDate,
  formatNumber,
  formatRelative,
  formatShortDate,
  formatTime,
  hostname,
  hourInTimeZone,
} from "./format";

describe("format utilities", () => {
  it("formats calendar dates in English and French without timezone drift", () => {
    expect(formatLongDate("2026-12-16", "en-US")).toBe("Wednesday, December 16, 2026");
    expect(formatLongDate("2026-12-16", "fr-FR")).toBe("Mercredi 16 décembre 2026");

    expect(formatMediumDate("2026-12-16", "en-US")).toBe("December 16, 2026");
    expect(formatMediumDate("2026-12-16", "fr-FR")).toBe("16 décembre 2026");

    expect(formatShortDate("2026-12-16", "en-US")).toContain("Dec 16");
    expect(formatShortDate("2026-12-16", "fr-FR")).toContain("16");

    expect(formatLongDate("", "en-US")).toBe("");
    expect(formatLongDate("not-a-date", "en-US")).toBe("not-a-date");
    expect(formatLongDate("2026-02-31", "en-US")).toBe("2026-02-31");
  });

  it("respects explicit timezone for timestamps, day keys, and clock hours", () => {
    // 23:30 UTC on Dec 16 is 00:30 CET on Dec 17 in Europe/Paris.
    const ts = "2026-12-16T23:30:00Z";

    expect(dayKeyInTimeZone(ts, "UTC")).toBe("2026-12-16");
    expect(dayKeyInTimeZone(ts, "Europe/Paris")).toBe("2026-12-17");
    expect(dayKeyInTimeZone(null, "UTC")).toBe("");

    expect(hourInTimeZone(new Date(ts), "UTC")).toBe(23);
    expect(hourInTimeZone(new Date(ts), "Europe/Paris")).toBe(0);

    expect(formatTime("2026-12-16T07:05:00Z", "fr-FR", "Europe/Paris")).toBe("08:05");
    expect(formatTime("2026-12-16T07:05:00Z", "en-GB", "UTC")).toBe("07:05");
    expect(formatTime(null)).toBe("—");

    expect(formatDateTime("2026-12-16T07:05:00Z", "fr-FR", "Europe/Paris")).toContain("08:05");
    expect(formatDayTime("2026-12-16T07:05:00Z", "en-US", "UTC")).toContain("16");
    expect(formatDateTime("invalid")).toBe("—");
  });

  it("formats relative times per locale", () => {
    const now = Date.parse("2026-12-16T12:00:00Z");

    expect(formatRelative("2026-12-16T11:59:45Z", "en-US", now)).toBe("now");
    expect(formatRelative("2026-12-16T11:59:45Z", "fr-FR", now)).toBe("maintenant");
    expect(formatRelative("2026-12-16T09:00:00Z", "en-US", now)).toBe("3 hours ago");
    expect(formatRelative("2026-12-16T09:00:00Z", "fr-FR", now)).toBe("il y a 3 heures");
    expect(formatRelative("2026-12-15T12:00:00Z", "en-US", now)).toBe("yesterday");
    expect(formatRelative(null, "en-US", now)).toBe("");
  });

  it("formats numbers, compact counts, durations, and hostnames", () => {
    expect(formatNumber(12_345, "en-US")).toBe("12,345");
    expect(formatNumber(null, "en-US")).toBe("—");
    expect(formatCompact(34_800, "en-US")).toBe("34.8K");

    expect(formatDuration(null)).toBe("—");
    expect(formatDuration(-10)).toBe("—");
    expect(formatDuration(850, "en-US")).toBe("850 ms");
    expect(formatDuration(42_000, "en-US")).toBe("42 s");
    expect(formatDuration(60_000, "en-US")).toBe("1 min");
    expect(formatDuration(83_000, "en-US")).toBe("1 min 23 s");
    expect(formatDuration(3_720_000, "en-US")).toBe("1 h 2 min");

    expect(hostname("https://www.arstechnica.com/tech-policy/2026/12/test")).toBe("arstechnica.com");
    expect(hostname("not-a-url")).toBe("not-a-url");
    expect(hostname("")).toBe("");
  });
});
