import type { MetadataRoute } from "next";
import { SITE_URL } from "@/lib/seo";

export const dynamic = "force-static";

/** Everything public may be crawled; the signed-in pages may not. */
export default function robots(): MetadataRoute.Robots {
  return {
    rules: { userAgent: "*", allow: "/", disallow: ["/numbers/", "/wallet/", "/support/", "/account/"] },
    sitemap: `${SITE_URL}/sitemap.xml`,
  };
}
