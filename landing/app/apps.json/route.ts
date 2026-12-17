import { siteIndex } from "@/lib/catalog";

export const dynamic = "force-static";

/** Every app in the catalog for the buy panel's "All apps" view, popular first:
 *  written at build time like the pages, so the homepage stays light. */
export async function GET() {
  const index = await siteIndex();
  return Response.json({ apps: index.apps.map((a) => ({ slug: a.apiSlug, name: a.name, from: a.from })) });
}
