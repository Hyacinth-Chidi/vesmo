import "@testing-library/jest-dom/vitest";
import { afterEach, beforeEach, vi } from "vitest";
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

// jsdom has no matchMedia. Tests run as if the device asks for reduced motion,
// so figures and charts show their final values at once; motion tests opt out.
beforeEach(() => {
  vi.stubGlobal("matchMedia", (q: string) => ({
    matches: q.includes("prefers-reduced-motion: reduce"), media: q, onchange: null,
    addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {}, dispatchEvent: () => false,
  }));
});

afterEach(() => {
  cleanup();
  queryClient.clear();
  sessionStorage.clear();
  navState.reset();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});
