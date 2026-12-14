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

/** Estimated order profit in kobo: credits at the credit value minus the 5SIM cost at the order's rate. */
export function orderProfitKobo(o: { credits: number; credit_value_kobo: number; cost_usd4: number | null; fx_kobo_per_usd: number }): number {
  return o.credits * o.credit_value_kobo - Math.floor(((o.cost_usd4 ?? 0) * o.fx_kobo_per_usd) / 10000);
}

/** toInput(300050, 2) → "3000.5": an integer in 10^-decimals units as editable text (no grouping, trailing zeros dropped). */
export function toInput(v: number, decimals: number): string {
  const neg = v < 0;
  const abs = BigInt(Math.abs(v));
  const unit = 10n ** BigInt(decimals);
  const frac = (abs % unit).toString().padStart(decimals, "0").replace(/0+$/, "");
  return `${neg ? "-" : ""}${abs / unit}${frac ? "." + frac : ""}`;
}
