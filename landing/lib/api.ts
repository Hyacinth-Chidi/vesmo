// Public API reads, same-origin (/v1/... is proxied to the Go binary by nginx in
// production and by Next in development). Failures return null: the site
// simply leaves that block out.

/** A pack priced in the list's currency, in its smallest unit (kobo, cents…). */
export type Pack = { id: number; name: string; credits: number; badge: string; price_minor: number };
export type PackCurrency = { code: string; symbol: string; digits: number };
/** No currency: top-ups aren't sold to that country, so the site shows no packs. */
export type PackList = { currency: PackCurrency | null; packs: Pack[] };
export type Service = { slug: string; name: string; from_credits: number | null; in_stock: boolean; country_count: number };

async function get<T>(path: string): Promise<T | null> {
  try {
    const r = await fetch(path, { headers: { Accept: "application/json" } });
    if (!r.ok) return null;
    return (await r.json()) as T;
  } catch {
    return null;
  }
}

/** Packs priced for a two-letter country ("ZZ" for US dollars). */
export async function getPacks(country: string): Promise<PackList | null> {
  return get<PackList>("/v1/packs?country=" + encodeURIComponent(country));
}

export async function getPopular(): Promise<Service[] | null> {
  const s = (await get<{ services: Service[] }>("/v1/catalog/services?popular=1&limit=8"))?.services;
  return s ? s.filter((x) => x.in_stock && x.from_credits !== null) : null;
}

/** A country an app is sold in, priced live. */
export type LiveCountry = { slug: string; name: string; iso: string; prefix: string; credits: number; success_rate: number | null; in_stock: boolean };
/** An app sold in a country, priced live. */
export type LiveService = { slug: string; name: string; credits: number; in_stock: boolean; success_rate: number | null };

const enc = encodeURIComponent;

/** An app's countries, cheapest first (in stock before out of stock). */
export async function getCountriesFor(service: string): Promise<LiveCountry[] | null> {
  return (await get<{ countries: LiveCountry[] }>(`/v1/catalog/services/${enc(service)}/countries?sort=price`))?.countries ?? null;
}

/** The apps sold in a country. */
export async function getServicesIn(country: string, q = ""): Promise<LiveService[] | null> {
  const query = q ? `?q=${enc(q)}` : "";
  return (await get<{ services: LiveService[] }>(`/v1/catalog/countries/${enc(country)}/services${query}`))?.services ?? null;
}

/** Apps whose name matches q, from the whole catalog. */
export async function searchServices(q: string): Promise<Service[] | null> {
  return (await get<{ services: Service[] }>(`/v1/catalog/services?q=${enc(q)}&limit=20`))?.services ?? null;
}

const group = new Intl.NumberFormat("en-NG");
/** 1240 → "1,240". */
export const digits = (n: number) => group.format(n);
/** A vCredit amount for running text: "V" and the number never wrap apart. */
export const vc = (n: number) => `V\u00a0${digits(n)}`;
