"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError } from "./api";

function asApiError(e: unknown): ApiError {
  return e instanceof ApiError ? e : new ApiError("Something went wrong. Please try again.", 0, "error");
}

const isAbort = (e: unknown) => (e as Error)?.name === "AbortError";

/** Loads path (null = idle). A failed reload keeps the last good data for the
 *  same path; a different path never shows the previous path's data. */
export function useApi<T>(path: string | null) {
  const [tick, setTick] = useState(0);
  const key = path === null ? null : `${path}#${tick}`;
  const [state, setState] = useState<{ key: string | null; path: string | null; data?: T; error?: ApiError }>({ key: null, path: null });

  useEffect(() => {
    if (key === null || path === null) return;
    const ctl = new AbortController();
    api<T>(path, { signal: ctl.signal }).then(
      (data) => setState({ key, path, data }),
      (e) => {
        if (!isAbort(e)) setState((s) => ({ key, path, data: s.path === path ? s.data : undefined, error: asApiError(e) }));
      },
    );
    return () => ctl.abort();
  }, [key, path]);

  const samePath = state.path === path;
  return {
    data: samePath ? state.data : undefined,
    error: samePath ? state.error : undefined,
    loading: key !== null && state.key !== key,
    reload: useCallback(() => setTick((t) => t + 1), []),
  };
}

function withParams(path: string, params: Record<string, string>): string {
  const [base, query = ""] = path.split("?");
  const q = new URLSearchParams(query);
  for (const [k, v] of Object.entries(params)) q.set(k, v);
  return `${base}?${q.toString()}`;
}

/** Newest-first list paged with before=<last id>. Changing path starts over. */
export function usePaged<T extends { id: number }>(path: string, key: string, limit = 50) {
  const [tick, setTick] = useState(0);
  const cur = `${path}#${tick}`;
  const [state, setState] = useState<{ key: string | null; items: T[]; hasMore: boolean; error?: ApiError }>({
    key: null, items: [], hasMore: false,
  });
  const [loadingMore, setLoadingMore] = useState(false);
  const busy = useRef(false);

  useEffect(() => {
    const ctl = new AbortController();
    api<Record<string, T[]>>(withParams(path, { limit: String(limit) }), { signal: ctl.signal }).then(
      (r) => {
        const items = r?.[key] ?? [];
        setState({ key: cur, items, hasMore: items.length === limit });
      },
      (e) => {
        if (!isAbort(e)) setState((s) => ({ ...s, key: cur, error: asApiError(e) }));
      },
    );
    return () => ctl.abort();
  }, [cur, path, key, limit]);

  const loadMore = useCallback(() => {
    if (busy.current || state.key !== cur || !state.hasMore || state.items.length === 0) return;
    busy.current = true;
    setLoadingMore(true);
    const before = String(state.items[state.items.length - 1].id);
    api<Record<string, T[]>>(withParams(path, { limit: String(limit), before })).then(
      (r) => {
        const more = r?.[key] ?? [];
        setState((s) => (s.key === cur ? { ...s, items: [...s.items, ...more], hasMore: more.length === limit, error: undefined } : s));
      },
      (e) => setState((s) => ({ ...s, error: asApiError(e) })),
    ).finally(() => {
      busy.current = false;
      setLoadingMore(false);
    });
  }, [state, cur, path, key, limit]);

  return {
    items: state.key === cur || state.key?.startsWith(path + "#") ? state.items : [],
    error: state.error,
    loading: state.key !== cur || loadingMore,
    hasMore: state.hasMore,
    loadMore,
    reload: useCallback(() => setTick((t) => t + 1), []),
  };
}
