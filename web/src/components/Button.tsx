import { forwardRef } from "react";
import type { ButtonHTMLAttributes, ReactNode } from "react";
import styles from "./Button.module.css";

type Variant = "primary" | "secondary" | "ghost" | "toggle";
type Size = "sm" | "md";

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant;
  size?: Size;
  icon?: ReactNode;
  /** Pour `variant="toggle"` : état actif (aria-pressed). */
  pressed?: boolean;
  /** Masque le libellé sur mobile (reste lu par les lecteurs d'écran). */
  compactLabel?: boolean;
  tone?: "default" | "accent" | "success";
}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = "secondary", size = "md", icon, pressed, compactLabel, tone = "default", className, children, ...rest },
  ref,
) {
  const cls = [
    styles.button,
    styles[variant],
    styles[size],
    tone !== "default" ? styles[tone] : "",
    pressed ? styles.pressed : "",
    compactLabel ? styles.compact : "",
    !children ? styles.iconOnly : "",
    className ?? "",
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <button
      ref={ref}
      type="button"
      className={cls}
      aria-pressed={variant === "toggle" ? !!pressed : undefined}
      {...rest}
    >
      {icon ? <span className={styles.icon}>{icon}</span> : null}
      {children ? <span className={styles.label}>{children}</span> : null}
    </button>
  );
});
