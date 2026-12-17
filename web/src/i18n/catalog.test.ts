import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { API_ERROR_CODES } from "../api/types";
import { createI18nInstance } from "./index";
import en from "./locales/en.json";
import fr from "./locales/fr.json";

/** Keys intentionally identical in English and French (verified against staleness below). */
const SAME_IN_BOTH_LOCALES = new Set<string>([
  "app.brand",
  "nav.briefing",
  "nav.runs",
  "topics.short.dev",
  "topics.short.sys",
  "story.sources",
  "story.tags",
  "explore.eyebrow",
  "runs.latest.tokens",
  "runs.table.sources",
  "runs.table.tokens",
  "runs.status.ok",
]);

function flatten(obj: Record<string, unknown>, prefix = ""): Record<string, string> {
  const result: Record<string, string> = {};
  for (const [key, value] of Object.entries(obj)) {
    const fullKey = prefix ? `${prefix}.${key}` : key;
    if (value && typeof value === "object" && !Array.isArray(value)) {
      Object.assign(result, flatten(value as Record<string, unknown>, fullKey));
    } else if (typeof value === "string") {
      result[fullKey] = value;
    } else {
      throw new Error(`Unexpected non-string i18n value at "${fullKey}"`);
    }
  }
  return result;
}

function extractPlaceholders(value: string): string[] {
  return [...value.matchAll(/\{\{\s*([^}]+?)\s*\}\}/g)].map((m) => m[1].trim()).sort();
}

function extractTransTags(value: string): string[] {
  return [...value.matchAll(/<\/?(\d+)>/g)].map((m) => m[0]).sort();
}

function walkSourceFiles(dir: string): string[] {
  const files: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === "test" || entry.name === "locales") continue;
      files.push(...walkSourceFiles(full));
    } else if (/\.(ts|tsx)$/.test(entry.name) && !/\.test\.(ts|tsx)$/.test(entry.name)) {
      files.push(full);
    }
  }
  return files;
}

describe("i18n catalog integrity", () => {
  const enFlat = flatten(en);
  const frFlat = flatten(fr);
  const enKeys = Object.keys(enFlat).sort();
  const frKeys = Object.keys(frFlat).sort();

  it("has exact key parity and complete _one/_other plural pairs between en.json and fr.json", () => {
    const missingInFr = enKeys.filter((k) => !(k in frFlat));
    const orphanInFr = frKeys.filter((k) => !(k in enFlat));

    expect(missingInFr, "Keys present in en.json but missing in fr.json").toEqual([]);
    expect(orphanInFr, "Orphan keys present in fr.json but missing in en.json").toEqual([]);

    for (const [locale, flat] of [
      ["en", enFlat],
      ["fr", frFlat],
    ] as const) {
      const brokenPlurals: string[] = [];
      for (const key of Object.keys(flat)) {
        if (key.endsWith("_one") && !(`${key.slice(0, -4)}_other` in flat)) {
          brokenPlurals.push(`${locale}:${key} missing _other`);
        }
        if (key.endsWith("_other") && !(`${key.slice(0, -6)}_one` in flat)) {
          brokenPlurals.push(`${locale}:${key} missing _one`);
        }
      }
      expect(brokenPlurals).toEqual([]);
    }
  });

  it("forbids empty or whitespace-only values in both catalogs", () => {
    const emptyEn = enKeys.filter((k) => enFlat[k].trim().length === 0);
    const emptyFr = frKeys.filter((k) => frFlat[k].trim().length === 0);

    expect(emptyEn).toEqual([]);
    expect(emptyFr).toEqual([]);
  });

  it("forbids untranslated identical strings outside the explicit allowlist and catches stale allowlist entries", () => {
    const unexpectedIdentical = enKeys.filter((k) => enFlat[k] === frFlat[k] && !SAME_IN_BOTH_LOCALES.has(k));
    expect(unexpectedIdentical, "Keys identical in EN and FR without being listed in SAME_IN_BOTH_LOCALES").toEqual([]);

    const missingAllowlist = [...SAME_IN_BOTH_LOCALES].filter((k) => !(k in enFlat) || !(k in frFlat));
    expect(missingAllowlist, "Stale SAME_IN_BOTH_LOCALES entries that no longer exist").toEqual([]);

    const divergedAllowlist = [...SAME_IN_BOTH_LOCALES].filter(
      (k) => k in enFlat && k in frFlat && enFlat[k] !== frFlat[k],
    );
    expect(divergedAllowlist, "Stale SAME_IN_BOTH_LOCALES entries that are no longer identical").toEqual([]);
  });

  it("maintains exact parity of {{var}} placeholders and <0>...</0> Trans tags across locales", () => {
    const placeholderDiffs: string[] = [];
    const transTagDiffs: string[] = [];

    for (const key of enKeys) {
      const enVars = extractPlaceholders(enFlat[key]);
      const frVars = extractPlaceholders(frFlat[key]);
      if (JSON.stringify(enVars) !== JSON.stringify(frVars)) {
        placeholderDiffs.push(`${key}: en=${JSON.stringify(enVars)} vs fr=${JSON.stringify(frVars)}`);
      }

      const enTags = extractTransTags(enFlat[key]);
      const frTags = extractTransTags(frFlat[key]);
      if (JSON.stringify(enTags) !== JSON.stringify(frTags)) {
        transTagDiffs.push(`${key}: en=${JSON.stringify(enTags)} vs fr=${JSON.stringify(frTags)}`);
      }
    }

    expect(placeholderDiffs).toEqual([]);
    expect(transTagDiffs).toEqual([]);
  });

  it("contains no dead or unused translation keys in web/src/", () => {
    const here = dirname(fileURLToPath(import.meta.url));
    const srcDir = join(here, "..");
    const files = walkSourceFiles(srcDir);

    const literalStrings = new Set<string>();
    for (const file of files) {
      const content = readFileSync(file, "utf8");
      for (const match of content.matchAll(/(?:"([^"\\\n]*)"|'([^'\\\n]*)')/g)) {
        const value = match[1] ?? match[2];
        if (value) literalStrings.add(value);
      }
    }

    const errorCodeKeys = new Set(API_ERROR_CODES.map((code) => `errors.codes.${code}`));
    const unusedKeys = enKeys.filter((key) => {
      if (literalStrings.has(key)) return false;
      if (errorCodeKeys.has(key)) return false;
      if (key.endsWith("_one") && literalStrings.has(key.slice(0, -4))) return false;
      if (key.endsWith("_other") && literalStrings.has(key.slice(0, -6))) return false;
      return true;
    });

    expect(
      unusedKeys,
      `Unused catalog keys not referenced in ${files.map((f) => relative(srcDir, f)).join(", ")}`,
    ).toEqual([]);
  });

  it("pluralizes zero and plural counts natively per Intl.PluralRules in EN and FR", () => {
    const enI18n = createI18nInstance("en");
    const frI18n = createI18nInstance("fr");

    expect(enI18n.t("counts.story", { count: 0 })).toBe("0 stories");
    expect(enI18n.t("counts.story", { count: 1 })).toBe("1 story");
    expect(enI18n.t("counts.story", { count: 3 })).toBe("3 stories");

    expect(frI18n.t("counts.story", { count: 0 })).toBe("0 sujet");
    expect(frI18n.t("counts.story", { count: 1 })).toBe("1 sujet");
    expect(frI18n.t("counts.story", { count: 3 })).toBe("3 sujets");
  });
});
