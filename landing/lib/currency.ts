// Prices in the visitor's currency. The site can't read a SIM card, so the
// browser's time zone stands in for the country: only the countries Korapay
// collects in map to themselves, everyone else gets US dollars (ZZ).

const ZONES: Record<string, string> = {
  "Africa/Lagos": "NG",
  "Africa/Nairobi": "KE",
  "Africa/Accra": "GH",
  "Africa/Johannesburg": "ZA",
  "Africa/Abidjan": "CI",
  "Africa/Douala": "CM",
  "Africa/Cairo": "EG",
  "Africa/Dar_es_Salaam": "TZ",
};

/** "Africa/Nairobi" → "KE"; any other zone → "ZZ" (priced in US dollars). */
export function countryFromTimeZone(tz: string): string {
  return ZONES[tz] ?? "ZZ";
}

/** The browser's time zone, or "" when it won't say. */
export function visitorTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone ?? "";
  } catch {
    return "";
  }
}

export type MoneyStyle = { symbol: string; digits: number };

const group = new Intl.NumberFormat("en-US");

/** An amount in the currency's smallest unit, integers only: 300000 ₦ → "₦3,000",
 *  68000 KSh → "KSh 680", 499 $ → "$4.99". Symbols longer than one character,
 *  or a letter, get a space. */
export function formatMinor(minor: number, c: MoneyStyle): string {
  const unit = 10 ** c.digits;
  const abs = Math.abs(minor);
  const frac = abs % unit;
  const whole = group.format((abs - frac) / unit);
  const num = frac === 0 ? whole : `${whole}.${String(frac).padStart(c.digits, "0")}`;
  const spaced = [...c.symbol].length > 1 || /[A-Za-z]/.test(c.symbol);
  return `${minor < 0 ? "-" : ""}${c.symbol}${spaced ? " " : ""}${num}`;
}

/** What a vCredit price is worth in the visitor's money, at the smallest pack's
 *  rate (as the wallet does): "≈ ₦15". Whole units from ten up, cents below;
 *  null without a currency or packs. */
export function creditEquivalent(
  list: { currency: MoneyStyle | null; packs: { credits: number; price_minor: number }[] } | null,
): ((credits: number) => string) | null {
  const currency = list?.currency;
  if (!list || !currency || list.packs.length === 0) return null;
  const small = list.packs.reduce((a, b) => (b.credits < a.credits ? b : a));
  if (small.credits <= 0) return null;
  const unit = 10 ** currency.digits;
  return (credits) => {
    const minor = (credits * small.price_minor) / small.credits;
    if (minor < 0.5) return `< ${formatMinor(1, currency)}`;
    const shown = minor >= 10 * unit ? Math.round(minor / unit) * unit : Math.round(minor);
    return `≈ ${formatMinor(shown, currency)}`;
  };
}

/** How each currency Vesmo collects is written; matches the backend's currencies table. */
export const CURRENCIES: Record<string, MoneyStyle> = {
  NGN: { symbol: "₦", digits: 2 },
  KES: { symbol: "KSh", digits: 2 },
  GHS: { symbol: "GH₵", digits: 2 },
  ZAR: { symbol: "R", digits: 2 },
  XOF: { symbol: "CFA", digits: 0 },
  XAF: { symbol: "FCFA", digits: 0 },
  EGP: { symbol: "E£", digits: 2 },
  TZS: { symbol: "TSh", digits: 2 },
  USD: { symbol: "$", digits: 2 },
};

/** An amount paid in a currency given by its code: (68000, "KES") → "KSh 680". */
export function formatPaid(minor: number, code: string): string {
  return formatMinor(minor, CURRENCIES[code] ?? { symbol: code, digits: 2 });
}

/** "KES" → "Kenyan Shilling"; the code itself when the browser can't name it. */
export function currencyName(code: string): string {
  try {
    return new Intl.DisplayNames(["en"], { type: "currency" }).of(code) ?? code;
  } catch {
    return code;
  }
}
