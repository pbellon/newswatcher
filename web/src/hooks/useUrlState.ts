import { useCallback, useEffect, useEffectEvent, useMemo, useRef, useState } from "react";
import { useSearchParams } from "react-router-dom";

/** Debounces a fast-changing value (e.g. a search input). */
export function useDebounced<T>(value: T, delay = 300): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const id = window.setTimeout(() => setDebounced(value), delay);
    return () => window.clearTimeout(id);
  }, [value, delay]);
  return debounced;
}

/**
 * Reads and updates URL search parameters in place so filters stay shareable.
 *
 * React Router v7 wraps `setSearchParams` in `startTransition`, which would
 * otherwise hide urgent filter feedback (and prevent `useDeferredValue` from
 * entering its stale state) while a Suspense query is pending. Keeping a short-
 * lived urgent mirror until the router commits gives immediate UI response and
 * proper stale dimming without dropping rapid filter clicks.
 */
export function useUrlParams() {
  const [params, setParams] = useSearchParams();
  const routerSearch = params.toString();
  const [pending, setPending] = useState<{ base: string; value: string } | null>(null);

  const activeSearch = pending && pending.base === routerSearch ? pending.value : routerSearch;
  const activeParams = useMemo(() => new URLSearchParams(activeSearch), [activeSearch]);

  const get = useCallback((key: string) => activeParams.get(key) ?? "", [activeParams]);

  const commit = useCallback(
    (build: (prev: URLSearchParams) => URLSearchParams) => {
      const next = build(new URLSearchParams(activeSearch));
      const nextSearch = next.toString();
      if (nextSearch !== routerSearch) {
        setPending({ base: routerSearch, value: nextSearch });
      } else {
        setPending(null);
      }
      setParams(next, { replace: true });
    },
    [activeSearch, routerSearch, setParams],
  );

  const set = useCallback(
    (updates: Record<string, string | null | undefined>) => {
      commit((next) => {
        for (const [key, value] of Object.entries(updates)) {
          if (value) next.set(key, value);
          else next.delete(key);
        }
        return next;
      });
    },
    [commit],
  );

  const clear = useCallback(
    (keep: string[] = []) => {
      commit((prev) => {
        const next = new URLSearchParams();
        for (const k of keep) {
          const v = prev.get(k);
          if (v) next.set(k, v);
        }
        return next;
      });
    },
    [commit],
  );

  return { params: activeParams, get, set, clear };
}

/**
 * Search input bound to a URL query parameter: keeps typing instant locally,
 * writes the debounced value to the URL, and resynchronizes if the URL changes
 * externally (browser navigation or filter reset).
 */
export function useSearchInput(urlValue: string, write: (value: string) => void, delay = 300) {
  const [input, setInput] = useState(urlValue);
  const debounced = useDebounced(input.trim(), delay);
  const pushed = useRef(urlValue);

  const onWrite = useEffectEvent((value: string) => {
    write(value);
  });

  useEffect(() => {
    if (urlValue !== pushed.current) {
      pushed.current = urlValue;
      setInput(urlValue);
    }
  }, [urlValue]);

  useEffect(() => {
    if (debounced !== pushed.current) {
      pushed.current = debounced;
      onWrite(debounced);
    }
  }, [debounced]);

  return [input, setInput] as const;
}
