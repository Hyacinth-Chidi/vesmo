import type { NextConfig } from "next";

const dev = process.env.NODE_ENV === "development";
const api = process.env.VESMO_API ?? "http://127.0.0.1:8080";

// Production is a static export served by nginx, which also proxies the few
// public API paths the site reads (/v1/packs, /v1/catalog/services,
// /v1/logos/, /v1/legal/) to the Go binary — same origin, no CORS.
// In development, Next proxies them.
const nextConfig: NextConfig = {
  turbopack: {
    rules: {
      "*.css": { loaders: ["@tailwindcss/turbopack"], as: "*.css" },
    },
  },
  ...(dev
    ? { rewrites: async () => [{ source: "/v1/:path*", destination: `${api}/v1/:path*` }] }
    : { output: "export" as const, trailingSlash: true, images: { unoptimized: true } }),
};

export default nextConfig;
