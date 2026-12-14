import { QueryClient } from "@tanstack/react-query";

/** Network failures (status 0) and server errors are retried, at most twice.
 *  The API saying no (4xx) never is: a 401 has already signed the panel out.
 *  Reads `status` structurally so this file needs nothing from ./api. */
export function shouldRetry(failureCount: number, error: unknown): boolean {
  const status = (error as { status?: unknown } | null)?.status;
  if (typeof status !== "number") return false;
  return failureCount < 2 && (status === 0 || status >= 500);
}

/** The panel's one cache. Hooks pass it explicitly, so pages need no provider. */
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: true,
      retry: shouldRetry,
      retryDelay: (attempt) => Math.min(500 * 2 ** attempt, 4000),
    },
  },
});
