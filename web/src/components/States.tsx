import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "./Button";
import { IconAlert, IconInbox, IconRefresh } from "./Icons";
import styles from "./States.module.css";

export function Skeleton({
  width,
  height = "1em",
  className,
}: {
  width?: string;
  height?: string;
  className?: string;
}) {
  return <span className={`${styles.skeleton} ${className ?? ""}`} style={{ width, height }} aria-hidden="true" />;
}

/** Story card loading skeleton. */
export function StorySkeleton({ variant = "standard" }: { variant?: "top" | "standard" | "brief" }) {
  if (variant === "brief") {
    return (
      <div className={styles.briefSkeleton} aria-hidden="true">
        <Skeleton width="2.5rem" height="1.1rem" />
        <Skeleton width="70%" height="0.95rem" />
      </div>
    );
  }
  return (
    <div className={`${styles.cardSkeleton} ${variant === "top" ? styles.topSkeleton : ""}`} aria-hidden="true">
      <div className={styles.row}>
        <Skeleton width="3rem" height="1.2rem" />
        <Skeleton width="6rem" height="0.8rem" />
      </div>
      <Skeleton width="85%" height={variant === "top" ? "1.6rem" : "1.25rem"} />
      {variant === "top" ? <Skeleton width="60%" height="1.6rem" /> : null}
      <Skeleton width="95%" height="0.9rem" />
      <Skeleton width="70%" height="0.9rem" />
    </div>
  );
}

export function LoadingRegion({ label, children }: { label?: string; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <div aria-busy="true">
      <output className="visually-hidden">{label ?? t("app.loading")}</output>
      {children}
    </div>
  );
}

export function ErrorBanner({ message, onRetry, title }: { message: string; onRetry?: () => void; title?: string }) {
  const { t } = useTranslation();
  return (
    <div className={styles.error} role="alert">
      <span className={styles.errorIcon}>
        <IconAlert size={18} />
      </span>
      <div className={styles.errorBody}>
        <strong>{title ?? t("errors.defaultTitle")}</strong>
        <span>{message}</span>
      </div>
      {onRetry ? (
        <Button size="sm" variant="secondary" icon={<IconRefresh size={14} />} onClick={onRetry}>
          {t("app.retry")}
        </Button>
      ) : null}
    </div>
  );
}

export function EmptyState({
  title,
  children,
  icon,
  action,
}: {
  title: string;
  children?: ReactNode;
  icon?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className={styles.empty}>
      <span className={styles.emptyIcon}>{icon ?? <IconInbox size={22} />}</span>
      <h2 className={styles.emptyTitle}>{title}</h2>
      {children ? <div className={styles.emptyText}>{children}</div> : null}
      {action ? <div className={styles.emptyAction}>{action}</div> : null}
    </div>
  );
}
