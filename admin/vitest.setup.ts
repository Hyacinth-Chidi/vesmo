import "@testing-library/jest-dom/vitest";
import { afterEach, vi } from "vitest";
import { cleanup } from "@testing-library/react";
import { navState } from "./test/nav";
import { queryClient } from "./lib/queryClient";

// Tests: no retry waits and no refetch when jsdom fires focus events.
queryClient.setDefaultOptions({
  queries: { ...queryClient.getDefaultOptions().queries, retryDelay: 0, refetchOnWindowFocus: false },
});

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: navState.push, replace: navState.replace, back: vi.fn(), refresh: vi.fn(), prefetch: vi.fn() }),
  usePathname: () => navState.pathname,
  useSearchParams: () => new URLSearchParams(navState.search),
}));

afterEach(() => {
  cleanup();
  queryClient.clear();
  sessionStorage.clear();
  navState.reset();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});
