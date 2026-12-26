import { readFile } from "node:fs/promises";
import { SLUG_OVERRIDES } from "@/content/slugs";

/** What GET /v1/catalog/export returns: in-stock listings and the apps and countries they name. */
export type CatalogExport = {
  generated_at: string;
  services: { slug: string; name: string; popular_rank: number | null }[];
  countries: { slug: string; name: string; iso: string; prefix: string }[];
  listings: { service: string; country: string; credits: number; stock: number }[];
};

export type CountryRow = { apiSlug: string; slug: string; name: string; iso: string; prefix: string; credits: number; stock: number };
export type AppRow = { apiSlug: string; slug: string; name: string; rank: number | null; credits: number; stock: number };

export type AppPage = {
  kind: "app"; slug: string; apiSlug: string; name: string; rank: number | null;
  from: number; stock: number; countries: CountryRow[]; // cheapest first
};
export type CountryPage = {
  kind: "country"; slug: string; apiSlug: string; name: string; iso: string; prefix: string;
  from: number; stock: number; apps: AppRow[]; // popular first, then cheapest
};
export type SiteIndex = {
  apps: AppPage[]; // popular first, then name
  countries: CountryPage[]; // by name
  bySlug: Map<string, AppPage | CountryPage>;
  totals: { countries: number; apps: number; stock: number };
};

/** A page address from a display name: "Côte d'Ivoire" → "cote-divoire". */
export function slugify(name: string, fallback: string): string {
  const slug = name
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/['’]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return slug || fallback;
}

const byName = (a: { name: string }, b: { name: string }) => a.name.localeCompare(b.name, "en");
const rankOrder = (a: number | null, b: number | null) => (a ?? Infinity) - (b ?? Infinity);

/** Turns the catalog export into the site's app and country pages. */
export function buildIndex(c: CatalogExport, overrides: Record<string, string> = SLUG_OVERRIDES): SiteIndex {
  const bySlug = new Map<string, AppPage | CountryPage>();
  const claim = (page: AppPage | CountryPage) => {
    const other = bySlug.get(page.slug);
    if (other) {
      throw new Error(
        `catalog: the page address "${page.slug}" is used by the ${other.kind} "${other.name}" (${other.apiSlug}) ` +
          `and the ${page.kind} "${page.name}" (${page.apiSlug}). Add "${page.kind}:${page.apiSlug}" to content/slugs.ts.`,
      );
    }
    bySlug.set(page.slug, page);
  };

  const apps = new Map<string, AppPage>();
  for (const s of c.services) {
    const page: AppPage = {
      kind: "app", apiSlug: s.slug, name: s.name, rank: s.popular_rank,
      slug: overrides[`app:${s.slug}`] ?? slugify(s.name, s.slug),
      from: 0, stock: 0, countries: [],
    };
    apps.set(s.slug, page);
  }
  const countries = new Map<string, CountryPage>();
  for (const k of c.countries) {
    const page: CountryPage = {
      kind: "country", apiSlug: k.slug, name: k.name, iso: k.iso, prefix: k.prefix,
      slug: overrides[`country:${k.slug}`] ?? slugify(k.name, k.slug),
      from: 0, stock: 0, apps: [],
    };
    countries.set(k.slug, page);
  }

  let stock = 0;
  for (const l of c.listings) {
    const app = apps.get(l.service);
    const country = countries.get(l.country);
    if (!app || !country) continue;
    stock += l.stock;
    app.countries.push({ apiSlug: country.apiSlug, slug: country.slug, name: country.name, iso: country.iso,
      prefix: country.prefix, credits: l.credits, stock: l.stock });
    country.apps.push({ apiSlug: app.apiSlug, slug: app.slug, name: app.name, rank: app.rank, credits: l.credits, stock: l.stock });
  }

  const appPages = [...apps.values()].filter((a) => a.countries.length > 0);
  for (const a of appPages) {
    a.countries.sort((x, y) => x.credits - y.credits || byName(x, y));
    a.from = a.countries[0].credits;
    a.stock = a.countries.reduce((n, r) => n + r.stock, 0);
  }
  appPages.sort((x, y) => rankOrder(x.rank, y.rank) || byName(x, y));

  const countryPages = [...countries.values()].filter((k) => k.apps.length > 0);
  for (const k of countryPages) {
    k.apps.sort((x, y) => rankOrder(x.rank, y.rank) || x.credits - y.credits || byName(x, y));
    k.from = Math.min(...k.apps.map((a) => a.credits));
    k.stock = k.apps.reduce((n, r) => n + r.stock, 0);
  }
  countryPages.sort(byName);

  for (const p of appPages) claim(p);
  for (const p of countryPages) claim(p);

  return { apps: appPages, countries: countryPages, bySlug, totals: { countries: countryPages.length, apps: appPages.length, stock } };
}

function check(c: unknown): CatalogExport {
  const v = c as Partial<CatalogExport> | null;
  if (!v || !Array.isArray(v.services) || !Array.isArray(v.countries) || !Array.isArray(v.listings)) {
    throw new Error("catalog: the export is missing services, countries or listings");
  }
  if (v.listings.length === 0) {
    // Every app and country page comes from this list, so there is no site to build.
    throw new Error("catalog: the price list is empty. Set the Credit value on the admin's Pricing page, then build the website again");
  }
  return v as CatalogExport;
}

/** Reads the catalog at build time: from VESMO_CATALOG_FILE when set, otherwise from the live API. */
export async function loadCatalog(): Promise<CatalogExport> {
  const file = process.env.VESMO_CATALOG_FILE;
  if (file) {
    return check(JSON.parse(await readFile(file, "utf8")));
  }
  const api = process.env.VESMO_API || "https://api.vesmo.techfamz.com";
  const res = await fetch(`${api}/v1/catalog/export`);
  if (!res.ok) {
    throw new Error(`catalog: ${api}/v1/catalog/export answered ${res.status}`);
  }
  return check(await res.json());
}

let memo: Promise<SiteIndex> | undefined;

/** The site's page index, built once per build. */
export function siteIndex(): Promise<SiteIndex> {
  memo ??= loadCatalog().then((c) => buildIndex(c));
  return memo;
}

/** The apps a page lists first: popular apps in rank order, then the ones with the most numbers. */
export function topApps(apps: AppPage[], n: number): AppPage[] {
  const ranked = apps.filter((a) => a.rank !== null);
  const rest = apps.filter((a) => a.rank === null).sort((x, y) => y.stock - x.stock || x.name.localeCompare(y.name));
  return [...ranked, ...rest].slice(0, n);
}

/** What every signed-in page gets from the build: the buy panel's lists and display names for order slugs. */
export type FrameBuild = {
  popular: AppRow[];
  countries: CountryRow[];
  names: Record<string, string>; // app API slug → display name
};

/** How many popular apps the buy panel lists before anyone searches. */
const POPULAR = 12;

export function frameBuildFrom(index: SiteIndex): FrameBuild {
  const rows: AppRow[] = index.apps.map((a) => ({ apiSlug: a.apiSlug, slug: a.slug, name: a.name, rank: a.rank, credits: a.from, stock: a.stock }));
  const ranked = rows.filter((a) => a.rank !== null);
  return {
    popular: (ranked.length > 0 ? ranked : rows).slice(0, POPULAR),
    countries: index.countries.map((c) => ({ apiSlug: c.apiSlug, slug: c.slug, name: c.name, iso: c.iso, prefix: c.prefix, credits: c.from, stock: c.stock })),
    names: Object.fromEntries(index.apps.map((a) => [a.apiSlug, a.name])),
  };
}

export async function frameBuild(): Promise<FrameBuild> {
  return frameBuildFrom(await siteIndex());
}
