"use client";

import { useCallback, useMemo } from "react";
import { keepPreviousData, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, ApiError } from "./api";
import { queryClient } from "./queryClient";

function asApiError(e: unknown): ApiError | undefined {
  if (e == null) return undefined;
  return e instanceof ApiError ? e : new ApiError("Something went wrong. Please try again.", 0, "error");
}

/** Loads path (null = idle) through the panel's cache.
 *  - A failed reload keeps the last good data for the same path.
 *  - A different path never shows the previous path's data, unless
 *    keepPrevious is set (the dashboard's period switch).
 *  - firstLoad: nothing to show yet (skeleton time); loading: a fetch is in flight. */
export function useApi<T>(path: string | null, opts: { keepPrevious?: boolean } = {}) {
  const q = useQuery({
    queryKey: ["api", path],
    queryFn: ({ signal }) => api<T>(path as string, { signal }),
    enabled: path !== null,
    placeholderData: opts.keepPrevious ? keepPreviousData : undefined,
  }, queryClient);
  const { refetch } = q;
  return {
    data: q.data,
    error: asApiError(q.error),
    loading: q.isFetching,
    firstLoad: path !== null && q.data === undefined && q.error == null,
    reload: useCallback(() => { void refetch(); }, [refetch]),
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
  const q = useInfiniteQuery({
    queryKey: ["api", path, "paged", key, limit],
    initialPageParam: null as string | null,
    queryFn: async ({ pageParam, signal }) => {
      const params: Record<string, string> = { limit: String(limit) };
      if (pageParam) params.before = pageParam;
      const r = await api<Record<string, T[]>>(withParams(path, params), { signal });
      return r?.[key] ?? [];
    },
    getNextPageParam: (last: T[]) => (last.length === limit ? String(last[last.length - 1].id) : undefined),
  }, queryClient);
  const { fetchNextPage, hasNextPage, isFetchingNextPage, refetch } = q;
  const items = useMemo(() => q.data?.pages.flat() ?? [], [q.data]);
  return {
    items,
    error: asApiError(q.error),
    loading: q.isFetching,
    firstLoad: q.data === undefined && q.error == null,
    hasMore: hasNextPage,
    loadMore: useCallback(() => {
      if (hasNextPage && !isFetchingNextPage) void fetchNextPage();
    }, [hasNextPage, isFetchingNextPage, fetchNextPage]),
    reload: useCallback(() => { void refetch(); }, [refetch]),
  };
}
