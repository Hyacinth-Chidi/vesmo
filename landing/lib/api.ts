// Public API reads, same-origin (/v1/... is proxied to the Go binary by nginx in
// production and by Next in development). Failures return null: the site
// simply leaves that block out.

export type Pack = { id: number; name: string; credits: number; badge: string; korapay_kobo: number };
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

export async function getPacks(): Promise<Pack[] | null> {
  return (await get<{ packs: Pack[] }>("/v1/packs"))?.packs ?? null;
}

export async function getPopular(): Promise<Service[] | null> {
  const s = (await get<{ services: Service[] }>("/v1/catalog/services?popular=1&limit=8"))?.services;
  return s ? s.filter((x) => x.in_stock && x.from_credits !== null) : null;
}

const group = new Intl.NumberFormat("en-NG");
/** 1240 → "1,240". */
export const digits = (n: number) => group.format(n);
/** 300000 kobo → "₦3,000"; keeps kobo when there are any. */
export const naira = (kobo: number) =>
  "₦" + (kobo % 100 === 0 ? group.format(kobo / 100) : new Intl.NumberFormat("en-NG", { minimumFractionDigits: 2 }).format(kobo / 100));
