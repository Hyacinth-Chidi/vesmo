import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";

const here = fileURLToPath(new URL("./", import.meta.url));

// Run tests with `npm test` (scripts/vitest.mjs fixes the Windows drive-letter case).
export default defineConfig({
  plugins: [react()],
  resolve: { alias: { "@": here } },
  test: {
    environment: "jsdom",
    setupFiles: ["./vitest.setup.ts"],
    include: ["**/*.test.{ts,tsx}"],
    exclude: ["node_modules/**", ".next/**", "out/**"],
  },
});
