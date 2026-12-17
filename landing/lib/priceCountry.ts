// The country whose currency the wallet prices packs in. Customers pick it in
// Account; until they do, the browser's time zone stands in for it.

import { countryFromTimeZone, visitorTimeZone } from "./currency";

/** The countries Korapay collects in, then everyone else in US dollars. */
export const PRICE_COUNTRIES: { code: string; name: string }[] = [
  { code: "NG", name: "Nigeria" },
  { code: "KE", name: "Kenya" },
  { code: "GH", name: "Ghana" },
  { code: "ZA", name: "South Africa" },
  { code: "CI", name: "Côte d'Ivoire" },
  { code: "CM", name: "Cameroon" },
  { code: "EG", name: "Egypt" },
  { code: "TZ", name: "Tanzania" },
  { code: "ZZ", name: "Other (US dollars)" },
];

const KEY = "vesmo.priceCountry";
const known = (code: string | null): code is string => PRICE_COUNTRIES.some((c) => c.code === code);

/** The saved country for prices, else the time zone's ("ZZ" = US dollars). */
export function priceCountry(): string {
  try {
    const saved = localStorage.getItem(KEY);
    if (known(saved)) return saved;
  } catch {
    // Storage blocked: fall through to the time zone.
  }
  return countryFromTimeZone(visitorTimeZone());
}

/** Saves the country for prices; codes not in PRICE_COUNTRIES are ignored. */
export function setPriceCountry(code: string): void {
  if (!known(code)) return;
  try {
    localStorage.setItem(KEY, code);
  } catch {
    // Storage blocked: the choice lasts until the page closes.
  }
}
