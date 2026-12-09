import type { NextConfig } from "next";

const dev = process.env.NODE_ENV === "development";
const api = process.env.VESMO_API ?? "http://127.0.0.1:8080";

// Production is a static export served by nginx, which also proxies
// /admin/v1/ to the Go binary (same origin). In development, Next proxies it.
const nextConfig: NextConfig = {
  turbopack: {
    rules: {
      "*.css": { loaders: ["@tailwindcss/turbopack"], as: "*.css" },
    },
  },
  ...(dev
    ? { rewrites: async () => [{ source: "/admin/v1/:path*", destination: `${api}/admin/v1/:path*` }] }
    : { output: "export" as const, trailingSlash: true, images: { unoptimized: true } }),
};

export default nextConfig;
