// Search-engine basics shared by the public pages: metadata with a canonical
// address and Open Graph tags, and schema.org structured data.

import type { Metadata } from "next";
import { site } from "./site";

export const SITE_URL = "https://vesmo.techfamz.com";

/** Title (used as is), description, canonical address and Open Graph tags for a page at `path` ("/x/"). */
export function pageMeta(p: { title: string; description: string; path: string }): Metadata {
  return {
    title: { absolute: p.title },
    description: p.description,
    alternates: { canonical: p.path },
    openGraph: { title: p.title, description: p.description, url: p.path, siteName: "Vesmo", type: "website" },
  };
}

export function breadcrumbLd(items: { name: string; path: string }[]): object {
  return {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: items.map((it, i) => ({ "@type": "ListItem", position: i + 1, name: it.name, item: SITE_URL + it.path })),
  };
}

export function faqLd(faq: { q: string; a: string }[]): object {
  return {
    "@context": "https://schema.org",
    "@type": "FAQPage",
    mainEntity: faq.map((f) => ({ "@type": "Question", name: f.q, acceptedAnswer: { "@type": "Answer", text: f.a } })),
  };
}

export function organizationLd(): object {
  return {
    "@context": "https://schema.org",
    "@type": "Organization",
    name: "Vesmo",
    url: SITE_URL + "/",
    logo: SITE_URL + "/icon.svg",
    email: site.supportEmail,
    parentOrganization: { "@type": "Organization", name: site.operator },
  };
}

/** The names people search for, where they differ from the country's full name. */
export const SHORT_NAMES: Record<string, string> = {
  "United Kingdom": "UK",
  "United States": "US",
  "United Arab Emirates": "UAE",
  "Democratic Republic of the Congo": "DR Congo",
};

export function shortName(country: string): string {
  return SHORT_NAMES[country] ?? country;
}
