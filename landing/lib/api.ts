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

const group = new Intl.NumberFormat("en-NG");
/** 1240 → "1,240". */
export const digits = (n: number) => group.format(n);
