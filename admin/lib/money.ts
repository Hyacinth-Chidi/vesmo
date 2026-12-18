// Exact money parsing and formatting. Amounts are integers in their unit
// (kobo, USD4 = $0.0001, basis points, credits). No floating point.

const DECIMAL = /^(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d+))?$/;

/** parseDecimal("3,000.5", 2) → 300050n; null for anything not a plain non-negative decimal. */
export function parseDecimal(input: string, decimals: number): bigint | null {
  const m = DECIMAL.exec(input.trim());
  if (!m) return null;
  const whole = m[1].replaceAll(",", "");
  const frac = m[2] ?? "";
  if (frac.length > decimals) return null;
  return BigInt(whole + frac.padEnd(decimals, "0"));
}

function toSafe(v: bigint | null): number | null {
  if (v === null || v > BigInt(Number.MAX_SAFE_INTEGER)) return null;
  return Number(v);
}

export const parseNairaToKobo = (s: string) => toSafe(parseDecimal(s, 2));
export const parsePercentToBP = (s: string) => toSafe(parseDecimal(s, 2));
export const parseUSDToUSD4 = (s: string) => toSafe(parseDecimal(s, 4));

/** parseMinor("680.5", 2) → 68050: an amount typed in a currency's major units. */
export const parseMinor = (s: string, digits: number) => toSafe(parseDecimal(s, digits));

/** parseUSD6("$0.003548") → 3548: millionths of a dollar; a leading "$" is allowed. */
export const parseUSD6 = (s: string) => toSafe(parseDecimal(s.trim().replace(/^\$\s*/, ""), 6));

function groupThousands(n: bigint): string {
  return n.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ",");
}

function fixed(v: number, decimals: number, prefix: string): string {
  const neg = v < 0;
  const abs = BigInt(Math.abs(v));
  const unit = 10n ** BigInt(decimals);
  const frac = (abs % unit).toString().padStart(decimals, "0");
  return `${neg ? "-" : ""}${prefix}${groupThousands(abs / unit)}${decimals ? "." + frac : ""}`;
}

/** 300050 → "₦3,000.50" */
export const formatKobo = (k: number) => fixed(k, 2, "₦");

/** 12190050 → "₦121,901": whole naira for headline figures. */
export const formatKoboWhole = (k: number) => fixed(Math.round(k / 100), 0, "₦");

/** 384000 → "$38.40": dollars to the cent, for balances. */
export const formatUSD = (u: number) => fixed(Math.round(u / 100), 2, "$");

/** 12000 → "$1.2000" */
export const formatUSD4 = (u: number) => fixed(u, 4, "$");

/** 12405000 → "$1,240.50": a USD4 amount to the cent, for reports. */
export const formatUSD4Money = (u: number) => formatUSD(u);

export type MoneyStyle = { symbol: string; digits: number };

/** 68050 KSh → "KSh 680.50", 3150 CFA → "CFA 3,150": minor units in a currency's own style. */
export function formatMinor(minor: number, { symbol, digits }: MoneyStyle): string {
  const spaced = symbol.length > 1 || /\p{L}/u.test(symbol);
  return fixed(minor, digits, spaced ? `${symbol} ` : symbol);
}

/** How each currency is written, as the backend writes it. */
const STYLES: Record<string, MoneyStyle> = {
  NGN: { symbol: "₦", digits: 2 }, KES: { symbol: "KSh", digits: 2 }, GHS: { symbol: "GH₵", digits: 2 },
  ZAR: { symbol: "R", digits: 2 }, XOF: { symbol: "CFA", digits: 0 }, XAF: { symbol: "FCFA", digits: 0 },
  EGP: { symbol: "E£", digits: 2 }, TZS: { symbol: "TSh", digits: 2 }, USD: { symbol: "$", digits: 2 },
};

export const styleFor = (code: string): MoneyStyle => STYLES[code] ?? { symbol: code, digits: 2 };

/** formatMicros(4990000, "EUR") → "€4.99": Google's micros (millionths) of any currency. */
export const formatMicros = (micros: number, code: string) =>
  new Intl.NumberFormat("en", { style: "currency", currency: code }).format(micros / 1e6);

/** formatIn(68000, "KES") → "KSh 680.00": minor units of the currency with that code. */
export const formatIn = (minor: number, code: string) => formatMinor(minor, styleFor(code));

/**
 * The lowest dollar price, in cents, at which a pack still nets its vCredits'
 * worth after a fee: ceil(credits × value ÷ (1 − fee)), as the backend works it out.
 */
export function floorCents(credits: number, valueUSD6: number, feeBP: number): number | null {
  const keep = 10000 - feeBP;
  if (keep <= 0 || credits <= 0) return null;
  const k = BigInt(keep);
  return Number((BigInt(credits) * BigInt(valueUSD6) + k - 1n) / k);
}

/** A rough naira figure for a USD4 amount: "≈ ₦1.9m", "≈ ₦640k", "≈ ₦980"; "" without a naira rate. */
export function formatNGNApprox(usd4: number, ngnRateE4: number): string {
  if (ngnRateE4 <= 0) return "";
  const neg = usd4 < 0;
  // naira = usd4/10⁴ dollars × rate/10⁴ kobo per dollar ÷ 100, rounded half up.
  const n = (BigInt(Math.abs(usd4)) * BigInt(ngnRateE4) + 5_000_000_000n) / 10_000_000_000n;
  const sign = neg && n > 0n ? "-" : "";
  if (n < 1000n) return `≈ ${sign}₦${n}`;
  const k = (n + 500n) / 1000n;
  if (k < 1000n) return `≈ ${sign}₦${k}k`;
  const tenths = (n + 50_000n) / 100_000n;
  const frac = tenths % 10n;
  return `≈ ${sign}₦${groupThousands(tenths / 10n)}${frac ? "." + frac : ""}m`;
}

/** 1 → "1 credit", 1234 → "1,234 credits" */
/** -400 → "-400", 12500 → "12,500" (the number beside a V coin). */
export function formatAmount(c: number): string {
  return (c < 0 ? "-" : "") + groupThousands(BigInt(Math.abs(c)));
}

export function formatCredits(c: number): string {
  const s = (c < 0 ? "-" : "") + groupThousands(BigInt(Math.abs(c)));
  return `${s} ${Math.abs(c) === 1 ? "credit" : "credits"}`;
}

/** 1550 → "15.5%", 25 → "0.25%" */
export function formatBP(bp: number): string {
  const neg = bp < 0;
  const abs = Math.abs(bp);
  const whole = Math.trunc(abs / 100);
  const frac = String(abs % 100).padStart(2, "0").replace(/0+$/, "");
  return `${neg ? "-" : ""}${whole}${frac ? "." + frac : ""}%`;
}

const dateFmt = new Intl.DateTimeFormat("en-GB", {
  timeZone: "Africa/Lagos", day: "numeric", month: "short", year: "numeric",
  hour: "2-digit", minute: "2-digit", hour12: false,
});

/** "2026-12-09T13:05:00Z" → "9 Dec 2026, 14:05" (Lagos time) */
export function formatDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const parts = Object.fromEntries(dateFmt.formatToParts(d).map((p) => [p.type, p.value]));
  return `${parts.day} ${parts.month} ${parts.year}, ${parts.hour}:${parts.minute}`;
}

/** 3667 → "$0.003667": millionths of a dollar, as the vCredit value is kept. */
export const formatUSD6 = (u: number) => fixed(u, 6, "$");

/** An order's estimated earnings in USD4: its credits at the vCredit value it was priced with, minus 5SIM's cost
 *  (truncated per order, as the dashboard sums it). */
export function orderEarningsUSD4(o: { credits: number; credit_value_usd6: number; cost_usd4: number | null }): number {
  return Math.floor((o.credits * o.credit_value_usd6) / 100) - (o.cost_usd4 ?? 0);
}

/** toInput(300050, 2) → "3000.5": an integer in 10^-decimals units as editable text (no grouping, trailing zeros dropped). */
export function toInput(v: number, decimals: number): string {
  const neg = v < 0;
  const abs = BigInt(Math.abs(v));
  const unit = 10n ** BigInt(decimals);
  const frac = (abs % unit).toString().padStart(decimals, "0").replace(/0+$/, "");
  return `${neg ? "-" : ""}${abs / unit}${frac ? "." + frac : ""}`;
}
