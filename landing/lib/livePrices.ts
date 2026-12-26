// Today's prices, for pages built with yesterday's. The build writes each app's
// and country's lowest price into the HTML, and that goes stale when the admin
// changes pricing or 5SIM changes its costs. Pages ask the server once when they
// open and show its prices instead, as the mobile app does.

import { useEffect, useState } from "react";
import type { CatalogExport } from "@/lib/catalog";

export type LivePrices = {
  /** An app's lowest price (API slug), as the build works it out. */
  app(slug: string): number | undefined;
  /** A country's lowest price (API slug). */
  country(slug: string): number | undefined;
  /** One app in one country. */
  listing(service: string, country: string): number | undefined;
  /** The name of the country where an app is cheapest. */
  cheapestCountry(slug: string): string | undefined;
};

const byName = (a: string, b: string) => a.localeCompare(b, "en");

/** The lowest prices in a catalog export, by the build's own rules (lib/catalog.ts buildIndex):
 *  listings count only when the export names their app and country, and ties go to the first name. */
export function pricesFrom(c: CatalogExport): LivePrices {
  const services = new Set(c.services.map((s) => s.slug));
  const names = new Map(c.countries.map((k) => [k.slug, k.name]));
  const apps = new Map<string, { credits: number; country: string }>();
  const countries = new Map<string, number>();
  const listings = new Map<string, number>();
  for (const l of c.listings) {
    const country = names.get(l.country);
    if (!services.has(l.service) || country === undefined) continue;
    listings.set(`${l.service}/${l.country}`, l.credits);
    const best = apps.get(l.service);
    if (!best || l.credits < best.credits || (l.credits === best.credits && byName(country, best.country) < 0)) {
      apps.set(l.service, { credits: l.credits, country });
    }
    countries.set(l.country, Math.min(countries.get(l.country) ?? Infinity, l.credits));
  }
  return {
    app: (slug) => apps.get(slug)?.credits,
    country: (slug) => countries.get(slug),
    listing: (service, country) => listings.get(`${service}/${country}`),
    cheapestCountry: (slug) => apps.get(slug)?.country,
  };
}

let known: Promise<LivePrices | null> | undefined;

/** Today's prices from the server (same origin), asked once per page however many
 *  lists want them. Null when the server can't answer; the next caller asks again. */
export function getLivePrices(): Promise<LivePrices | null> {
  known ??= fetch("/v1/catalog/export", { headers: { Accept: "application/json" } })
    .then(async (r) => {
      if (!r.ok) return null;
      const c = (await r.json()) as Partial<CatalogExport> | null;
      if (!c || !Array.isArray(c.services) || !Array.isArray(c.countries) || !Array.isArray(c.listings)) return null;
      return pricesFrom(c as CatalogExport);
    })
    .catch(() => null)
    .then((p) => {
      if (p === null) known = undefined;
      return p;
    });
  return known;
}

/** Tests: start each one without the last one's prices. */
export function forgetLivePrices() {
  known = undefined;
}

/** Today's prices once the server answers; null before that or when it can't.
 *  With `wanted` false it asks nothing (for a caller that has no price to update). */
export function useLivePrices(wanted = true): LivePrices | null {
  const [prices, setPrices] = useState<LivePrices | null>(null);
  useEffect(() => {
    if (!wanted) return;
    let live = true;
    void getLivePrices().then((p) => live && setPrices(p));
    return () => {
      live = false;
    };
  }, [wanted]);
  return prices;
}
