import "@testing-library/jest-dom/vitest";
import { afterEach, vi } from "vitest";
import { cleanup } from "@testing-library/react";
import { resolve } from "node:path";

// Mirror next.config.ts (trailingSlash: true in the exported site) so links render as built.
process.env.__NEXT_TRAILING_SLASH = "true";
// The build reads the catalog from the API; tests read this fixture instead.
process.env.VESMO_CATALOG_FILE = resolve(process.cwd(), "test/fixtures/catalog.json");

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
});
