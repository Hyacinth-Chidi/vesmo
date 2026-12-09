import { vi } from "vitest";

// Shared state behind the next/navigation mock installed in vitest.setup.ts.
export const navState = {
  pathname: "/",
  search: "",
  push: vi.fn((url: string) => navState.apply(url)),
  replace: vi.fn((url: string) => navState.apply(url)),
  apply(url: string) {
    const u = new URL(url, "http://admin.test");
    navState.pathname = u.pathname;
    navState.search = u.search.replace(/^\?/, "");
  },
  reset() {
    navState.pathname = "/";
    navState.search = "";
    navState.push.mockClear();
    navState.replace.mockClear();
  },
};
