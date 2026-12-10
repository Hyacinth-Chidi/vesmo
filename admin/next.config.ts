import type { NextConfig } from "next";

const dev = process.env.NODE_ENV === "development";
const api = process.env.VESMO_API ?? "http://127.0.0.1:8080";

// Production is a static export served by nginx, which also proxies
// /admin/v1/ (and the public /v1/logos/ tiles) to the Go binary (same
// origin). In development, Next proxies them.
const nextConfig: NextConfig = {
  turbopack: {
    rules: {
      "*.css": { loaders: ["@tailwindcss/turbopack"], as: "*.css" },
    },
  },
  ...(dev
    ? { rewrites: async () => [
        { source: "/admin/v1/:path*", destination: `${api}/admin/v1/:path*` },
        { source: "/v1/logos/:path*", destination: `${api}/v1/logos/:path*` },
      ] }
    : { output: "export" as const, trailingSlash: true, images: { unoptimized: true } }),
};

export default nextConfig;
