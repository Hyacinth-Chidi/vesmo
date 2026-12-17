import type { MetadataRoute } from "next";
import { siteIndex } from "@/lib/catalog";
import { SITE_URL } from "@/lib/seo";

export const dynamic = "force-static";

/** The fixed public pages, then one entry per app and per country page. */
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const index = await siteIndex();
  const fixed = ["/", "/privacy/", "/terms/", "/delete-account/"];
  const pages = [...index.apps, ...index.countries].map((p) => `/virtual-number/${p.slug}/`);
  return [...fixed, ...pages].map((path) => ({ url: SITE_URL + path }));
}
