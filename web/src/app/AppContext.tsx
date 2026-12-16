import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import { api } from "../api/client";
import type { Domain, Meta, Status, Topic } from "../api/types";

export type Theme = "dark" | "light";

const THEME_KEY = "newswatcher:theme";

// Repli si /api/meta est indisponible : l'UI reste utilisable.
const FALLBACK_META: Meta = {
  default_domain: "tech",
  domains: [
    {
      id: "tech",
      name: "Veille Tech",
      language: "fr",
      topics: [
        { id: "ia", name: "Intelligence artificielle", description: "" },
        { id: "dev", name: "Développement informatique", description: "" },
        { id: "secu", name: "Sécurité informatique", description: "" },
      ],
    },
  ],
};

interface AppContextValue {
  meta: Meta;
  metaLoaded: boolean;
  domain: Domain;
  topics: Topic[];
  topicName: (id: string) => string;
  status: Status | null;
  refreshStatus: () => void;
  theme: Theme;
  toggleTheme: () => void;
}

const AppContext = createContext<AppContextValue | null>(null);

function readTheme(): Theme {
  const attr = document.documentElement.dataset.theme;
  return attr === "light" ? "light" : "dark";
}

export function AppProvider({ children }: { children: ReactNode }) {
  const [meta, setMeta] = useState<Meta>(FALLBACK_META);
  const [metaLoaded, setMetaLoaded] = useState(false);
  const [status, setStatus] = useState<Status | null>(null);
  const [theme, setTheme] = useState<Theme>(readTheme);

  useEffect(() => {
    const ctrl = new AbortController();
    api
      .meta(ctrl.signal)
      .then((m) => {
        if (m && Array.isArray(m.domains) && m.domains.length > 0) setMeta(m);
        setMetaLoaded(true);
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setMetaLoaded(true);
      });
    return () => ctrl.abort();
  }, []);

  const domain = useMemo<Domain>(
    () => meta.domains.find((d) => d.id === meta.default_domain) ?? meta.domains[0] ?? FALLBACK_META.domains[0],
    [meta],
  );

  const refreshStatus = useCallback(() => {
    api
      .status(domain.id)
      .then(setStatus)
      .catch(() => setStatus(null));
  }, [domain.id]);

  useEffect(() => {
    refreshStatus();
    // Rafraîchit le compteur quand l'onglet revient au premier plan.
    const onVisible = () => {
      if (document.visibilityState === "visible") refreshStatus();
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => document.removeEventListener("visibilitychange", onVisible);
  }, [refreshStatus]);

  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    document.querySelector('meta[name="theme-color"]')?.setAttribute("content", theme === "light" ? "#f7f4ee" : "#1e1e2e");
    try {
      localStorage.setItem(THEME_KEY, theme);
    } catch {
      // stockage indisponible (navigation privée) : on ignore.
    }
  }, [theme]);

  const toggleTheme = useCallback(() => setTheme((t) => (t === "dark" ? "light" : "dark")), []);

  const topicName = useCallback(
    (id: string) => domain.topics.find((t) => t.id === id)?.name ?? id,
    [domain],
  );

  const value = useMemo<AppContextValue>(
    () => ({
      meta,
      metaLoaded,
      domain,
      topics: domain.topics,
      topicName,
      status,
      refreshStatus,
      theme,
      toggleTheme,
    }),
    [meta, metaLoaded, domain, topicName, status, refreshStatus, theme, toggleTheme],
  );

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>;
}

export function useApp(): AppContextValue {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error("useApp doit être utilisé dans <AppProvider>");
  return ctx;
}

/** Libellé court d'un thème pour les pastilles (IA / Dev / Sécu). */
export function topicShortLabel(id: string, name?: string): string {
  switch (id) {
    case "ia":
      return "IA";
    case "dev":
      return "Dev";
    case "secu":
      return "Sécu";
    default:
      if (name && name.length <= 14) return name;
      return id.charAt(0).toUpperCase() + id.slice(1);
  }
}
