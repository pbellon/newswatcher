import type { ReactNode } from "react";
import styles from "./StaleRegion.module.css";

export interface StaleRegionProps {
  stale: boolean;
  className?: string;
  children: ReactNode;
}

/**
 * Wraps async content whose data is refreshing in the background.
 * Sets `aria-busy` immediately while delaying visual dimming by 100ms via CSS
 * so fast LAN responses never flash.
 */
export function StaleRegion({ stale, className, children }: StaleRegionProps) {
  return (
    <div
      className={className ? `${styles.region} ${className}` : styles.region}
      data-stale={stale ? "true" : "false"}
      aria-busy={stale}
    >
      {children}
    </div>
  );
}
