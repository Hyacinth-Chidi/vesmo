import "@testing-library/jest-dom/vitest";
import { afterEach, vi } from "vitest";
import { cleanup } from "@testing-library/react";

// Mirror next.config.ts (trailingSlash: true in the exported site) so links render as built.
process.env.__NEXT_TRAILING_SLASH = "true";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});
