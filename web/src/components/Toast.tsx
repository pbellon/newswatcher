import { createContext, useCallback, useContext, useEffect, useEffectEvent, useMemo, useRef, useState } from "react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import styles from "./Toast.module.css";

export type ToastKind = "info" | "error" | "success";

export interface ToastAction {
  label: string;
  onClick: () => void;
}

export interface ToastOptions {
  action?: ToastAction;
  /** Replaces any existing toast carrying the same key (e.g. `"triage"`). */
  key?: string;
  duration?: number;
}

interface ToastItem {
  id: number;
  kind: ToastKind;
  message: string;
  action?: ToastAction;
  key?: string;
  duration: number;
}

interface ToastContextValue {
  notify: (message: string, kind?: ToastKind, options?: ToastOptions) => void;
}

const ToastContext = createContext<ToastContextValue>({ notify: () => {} });

function ToastEntry({ item, onDismiss }: { item: ToastItem; onDismiss: (id: number) => void }) {
  const { t } = useTranslation();

  // `useEffectEvent` keeps the latest dismiss handler without resetting the timer.
  const handleAutoDismiss = useEffectEvent(() => {
    onDismiss(item.id);
  });

  useEffect(() => {
    const timer = window.setTimeout(handleAutoDismiss, item.duration);
    return () => window.clearTimeout(timer);
  }, [item.id, item.duration]);

  return (
    <output className={`${styles.toast} ${styles[item.kind]}`}>
      <span className={styles.message}>{item.message}</span>
      {item.action ? (
        <button
          type="button"
          className={styles.action}
          onClick={() => {
            item.action?.onClick();
            onDismiss(item.id);
          }}
        >
          {item.action.label}
        </button>
      ) : null}
      <button type="button" className={styles.close} onClick={() => onDismiss(item.id)} aria-label={t("app.close")}>
        ×
      </button>
    </output>
  );
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const nextId = useRef(1);

  const dismiss = useCallback((id: number) => {
    setToasts((ts) => ts.filter((t) => t.id !== id));
  }, []);

  const notify = useCallback((message: string, kind: ToastKind = "info", options: ToastOptions = {}) => {
    const id = nextId.current++;
    const duration = options.duration ?? (kind === "error" ? 6000 : options.action ? 5000 : 3500);
    setToasts((ts) => {
      const kept = options.key ? ts.filter((t) => t.key !== options.key) : ts;
      return [...kept.slice(-2), { id, kind, message, action: options.action, key: options.key, duration }];
    });
  }, []);

  const value = useMemo(() => ({ notify }), [notify]);

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className={styles.region} aria-live="polite">
        {toasts.map((item) => (
          <ToastEntry key={item.id} item={item} onDismiss={dismiss} />
        ))}
      </div>
    </ToastContext.Provider>
  );
}

export function useToast(): ToastContextValue {
  return useContext(ToastContext);
}
