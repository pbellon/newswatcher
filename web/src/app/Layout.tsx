import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation } from "react-router-dom";
import { IconBriefing, IconMemory, IconMoon, IconRuns, IconSearch, IconSun } from "../components/Icons";
import { useInstanceConfig } from "../queries/hooks";
import { statusQueryOptions } from "../queries/options";
import { useApp } from "./AppContext";
import styles from "./Layout.module.css";

const NAV = [
  {
    to: "/",
    labelKey: "nav.briefing",
    icon: IconBriefing,
    match: (p: string) => p === "/" || p.startsWith("/editions"),
  },
  {
    to: "/explore",
    labelKey: "nav.search",
    icon: IconSearch,
    match: (p: string) => p.startsWith("/explore"),
  },
  {
    to: "/memory",
    labelKey: "nav.memory",
    icon: IconMemory,
    match: (p: string) => p.startsWith("/memory"),
  },
  {
    to: "/runs",
    labelKey: "nav.runs",
    icon: IconRuns,
    match: (p: string) => p.startsWith("/runs"),
  },
] as const;

export function Layout() {
  const { t } = useTranslation();
  const { domain } = useInstanceConfig();
  const { theme, toggleTheme } = useApp();
  const location = useLocation();

  // Keep status non-suspending so a transient badge error never blocks navigation.
  const { data: status } = useQuery(statusQueryOptions(domain.id));
  const unread = status?.unread_count ?? 0;
  const brand = t("app.brand");

  useEffect(() => {
    document.title = unread > 0 ? `(${unread}) ${brand}` : brand;
  }, [unread, brand]);

  // Scroll to top when navigating between routes (but not when changing filters).
  useEffect(() => {
    window.scrollTo({ top: 0 });
  }, [location.pathname]);

  const renderLinks = (variant: "top" | "bottom") =>
    NAV.map((item) => {
      const Icon = item.icon;
      const badge = item.to === "/" && unread > 0 ? unread : 0;
      const active = item.match(location.pathname);
      return (
        <Link
          key={item.to}
          to={item.to}
          className={`${variant === "top" ? styles.navLink : styles.tabLink} ${active ? styles.active : ""}`}
          aria-current={active ? "page" : undefined}
        >
          <Icon size={variant === "top" ? 16 : 20} className={styles.navIcon} />
          <span className={styles.navLabel}>{t(item.labelKey)}</span>
          {badge > 0 ? (
            <span className={styles.badge} aria-label={t("nav.unreadBadge", { count: badge })}>
              {badge > 99 ? "99+" : badge}
            </span>
          ) : null}
        </Link>
      );
    });

  return (
    <div className={styles.shell}>
      <a href="#main-content" className="skip-link">
        {t("app.skipToContent")}
      </a>
      <header className={styles.header}>
        <div className={styles.headerInner}>
          <Link to="/" className={styles.brand} aria-label={t("app.brandAria")}>
            <span className={styles.brandMark} aria-hidden="true">
              N
            </span>
            <span className={styles.brandText}>
              {brand}
              <span className={styles.brandDomain}>{domain.name}</span>
            </span>
          </Link>

          <nav className={styles.nav} aria-label={t("nav.primaryLabel")}>
            {renderLinks("top")}
          </nav>

          <button
            type="button"
            className={styles.themeToggle}
            onClick={toggleTheme}
            aria-label={theme === "dark" ? t("app.theme.toLight") : t("app.theme.toDark")}
            title={theme === "dark" ? t("app.theme.lightTitle") : t("app.theme.darkTitle")}
          >
            {theme === "dark" ? <IconSun size={17} /> : <IconMoon size={17} />}
          </button>
        </div>
      </header>

      <main id="main-content" className={styles.main} tabIndex={-1}>
        <Outlet />
      </main>

      <nav className={styles.tabBar} aria-label={t("nav.mobileLabel")}>
        {renderLinks("bottom")}
      </nav>
    </div>
  );
}
