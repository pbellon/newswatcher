import { createInstance } from "i18next";
import type { i18n as I18nInstance, TFunction } from "i18next";
import { initReactI18next } from "react-i18next";
import { ApiError } from "../api/client";
import { API_ERROR_CODES } from "../api/types";
import type { ApiErrorCode } from "../api/types";
import en from "./locales/en.json";
import fr from "./locales/fr.json";
import "./types";

export type SupportedLanguage = "en" | "fr";

const KNOWN_ERROR_CODES = new Set<string>(API_ERROR_CODES);

export function normalizeLanguage(language: string | null | undefined): SupportedLanguage {
  const lower = (language ?? "").trim().toLowerCase();
  if (lower === "fr" || lower.startsWith("fr-")) return "fr";
  return "en";
}

export function languageToLocale(language: SupportedLanguage): string {
  return language === "fr" ? "fr-FR" : "en-US";
}

/**
 * Creates a self-contained i18next instance backed by statically bundled JSON
 * catalogs. Used both for the app singleton and for isolated test renders.
 */
export function createI18nInstance(language: SupportedLanguage = "en"): I18nInstance {
  const instance = createInstance();
  void instance.use(initReactI18next).init({
    lng: language,
    fallbackLng: "en",
    supportedLngs: ["en", "fr"],
    resources: {
      en: { translation: en },
      fr: { translation: fr },
    },
    defaultNS: "translation",
    interpolation: {
      escapeValue: false,
    },
  });
  return instance;
}

export const i18n = createI18nInstance("en");

/** Synchronizes both the i18next singleton and `<html lang>` with the instance language. */
export function syncDocumentLanguage(language: SupportedLanguage, instance: I18nInstance = i18n): void {
  if (typeof document !== "undefined" && document.documentElement.lang !== language) {
    document.documentElement.lang = language;
  }
  if (instance.language !== language) {
    void instance.changeLanguage(language);
  }
}

/** Translates an `ApiError` via its stable machine `code`, falling back to `unexpected`. */
export function translateError(err: unknown, t: TFunction): string {
  if (err instanceof ApiError) {
    const code: ApiErrorCode = KNOWN_ERROR_CODES.has(err.code) ? (err.code as ApiErrorCode) : "unexpected";
    return t(`errors.codes.${code}`);
  }
  return t("errors.codes.unexpected");
}
