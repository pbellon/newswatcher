import { useCallback, useEffect, useRef, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useDebounced } from "./useAsync";

/** Lecture/écriture de paramètres d'URL (filtres partageables, historique propre). */
export function useUrlParams() {
  const [params, setParams] = useSearchParams();

  const get = useCallback((key: string) => params.get(key) ?? "", [params]);

  const set = useCallback(
    (updates: Record<string, string | null | undefined>) => {
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev);
          for (const [key, value] of Object.entries(updates)) {
            if (value) next.set(key, value);
            else next.delete(key);
          }
          return next;
        },
        { replace: true },
      );
    },
    [setParams],
  );

  const clear = useCallback((keep: string[] = []) => {
    setParams(
      (prev) => {
        const next = new URLSearchParams();
        for (const k of keep) {
          const v = prev.get(k);
          if (v) next.set(k, v);
        }
        return next;
      },
      { replace: true },
    );
  }, [setParams]);

  return { params, get, set, clear };
}

/**
 * Champ de recherche lié à un paramètre d'URL : saisie fluide en local,
 * écriture dans l'URL après un délai, et resynchronisation si l'URL change
 * (retour arrière, réinitialisation).
 */
export function useSearchInput(key: string, urlValue: string, write: (value: string) => void, delay = 300) {
  const [input, setInput] = useState(urlValue);
  const debounced = useDebounced(input.trim(), delay);
  const pushed = useRef(urlValue);

  useEffect(() => {
    if (urlValue !== pushed.current) {
      pushed.current = urlValue;
      setInput(urlValue);
    }
  }, [urlValue]);

  useEffect(() => {
    if (debounced !== urlValue) {
      pushed.current = debounced;
      write(debounced);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debounced, key]);

  return [input, setInput] as const;
}
