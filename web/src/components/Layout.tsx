import { useEffect } from "react";
import { Link, Outlet, useLocation } from "react-router-dom";
import { useApp } from "../app/AppContext";
import { IconBriefing, IconMemory, IconMoon, IconRuns, IconSearch, IconSun } from "./Icons";
import styles from "./Layout.module.css";

const NAV = [
  { to: "/", label: "Briefing", icon: IconBriefing, match: (p: string) => p === "/" || p.startsWith("/editions") },
  { to: "/explore", label: "Recherche", icon: IconSearch, match: (p: string) => p.startsWith("/explore") },
  { to: "/memory", label: "Mémoire", icon: IconMemory, match: (p: string) => p.startsWith("/memory") },
  { to: "/runs", label: "Runs", icon: IconRuns, match: (p: string) => p.startsWith("/runs") },
] as const;

export function Layout() {
  const { status, theme, toggleTheme, domain } = useApp();
  const location = useLocation();
  const unread = status?.unread_count ?? 0;

  useEffect(() => {
    document.title = unread > 0 ? `(${unread}) Newswatcher` : "Newswatcher";
  }, [unread]);

  // Remonte en haut à chaque changement de page (pas de filtre).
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
          <span className={styles.navLabel}>{item.label}</span>
          {badge > 0 ? (
            <span className={styles.badge} aria-label={`${badge} non lu${badge > 1 ? "s" : ""}`}>
              {badge > 99 ? "99+" : badge}
            </span>
          ) : null}
        </Link>
      );
    });

  return (
    <div className={styles.shell}>
      <a href="#contenu" className="skip-link">
        Aller au contenu
      </a>
      <header className={styles.header}>
        <div className={styles.headerInner}>
          <Link to="/" className={styles.brand} aria-label="Newswatcher — briefing du jour">
            <span className={styles.brandMark} aria-hidden="true">
              N
            </span>
            <span className={styles.brandText}>
              Newswatcher
              <span className={styles.brandDomain}>{domain.name}</span>
            </span>
          </Link>

          <nav className={styles.nav} aria-label="Navigation principale">
            {renderLinks("top")}
          </nav>

          <button
            type="button"
            className={styles.themeToggle}
            onClick={toggleTheme}
            aria-label={theme === "dark" ? "Passer au thème clair" : "Passer au thème sombre"}
            title={theme === "dark" ? "Thème clair" : "Thème sombre"}
          >
            {theme === "dark" ? <IconSun size={17} /> : <IconMoon size={17} />}
          </button>
        </div>
      </header>

      <main id="contenu" className={styles.main} tabIndex={-1}>
        <Outlet />
      </main>

      <nav className={styles.tabBar} aria-label="Navigation mobile">
        {renderLinks("bottom")}
      </nav>
    </div>
  );
}
