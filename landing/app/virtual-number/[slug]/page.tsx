import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { AppPageView, appDescription } from "@/components/seo/AppPageView";
import { CountryPageView, countryDescription } from "@/components/seo/CountryPageView";
import { frameBuildFrom, siteIndex } from "@/lib/catalog";
import { pageMeta } from "@/lib/seo";

type Props = { params: Promise<{ slug: string }> };

/** Only the pages the build knows about exist; any other address is a 404. */
export const dynamicParams = false;

/** One page per app and per country with numbers in stock. */
export async function generateStaticParams(): Promise<{ slug: string }[]> {
  const index = await siteIndex();
  return [...index.apps, ...index.countries].map((p) => ({ slug: p.slug }));
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params;
  const page = (await siteIndex()).bySlug.get(slug);
  if (!page) return {};
  const path = `/virtual-number/${page.slug}/`;
  return page.kind === "app"
    ? pageMeta({ title: `${page.name} virtual number for SMS verification | Vesmo`, description: appDescription(page), path })
    : pageMeta({ title: `${page.name} virtual phone number (${page.prefix}) | Vesmo`, description: countryDescription(page), path });
}

export default async function VirtualNumberPage({ params }: Props) {
  const { slug } = await params;
  const index = await siteIndex();
  const page = index.bySlug.get(slug);
  if (!page) notFound();
  const build = frameBuildFrom(index);
  return page.kind === "app" ? (
    <AppPageView page={page} index={index} build={build} />
  ) : (
    <CountryPageView page={page} index={index} build={build} />
  );
}
