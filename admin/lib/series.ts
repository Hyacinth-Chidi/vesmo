import type { Series, Totals } from "./types";

/** Profit's change against the previous period, as a fraction (0.184 = +18.4%).
 *  Null when there is nothing to compare with (no previous period, or it was 0). */
export function profitChange(cur: number, prev: Totals | null): number | null {
  if (!prev || prev.est_profit_kobo === 0) return null;
  return (cur - prev.est_profit_kobo) / Math.abs(prev.est_profit_kobo);
}

/** 0.18389 → "+18.4%", -0.032 → "−3.2%" (a real minus sign). */
export function formatChange(r: number): string {
  const v = Math.round(r * 1000) / 10;
  if (v === 0) return "0.0%";
  return `${v > 0 ? "+" : "−"}${Math.abs(v).toFixed(1)}%`;
}

/** Linear resampling to n values: how the chart morphs between periods. */
export function resample(values: number[], n: number): number[] {
  if (n <= 0) return [];
  if (values.length === 0) return Array(n).fill(0);
  if (n === 1) return [values[values.length - 1]];
  if (values.length === 1) return Array(n).fill(values[0]);
  return Array.from({ length: n }, (_, i) => {
    const x = (i * (values.length - 1)) / (n - 1);
    const lo = Math.floor(x);
    const hi = Math.min(lo + 1, values.length - 1);
    return values[lo] + (values[hi] - values[lo]) * (x - lo);
  });
}

const lagos = (opts: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat("en-GB", { timeZone: "Africa/Lagos", ...opts });
const hourFmt = lagos({ hour: "2-digit", minute: "2-digit", hour12: false });
const dayFmt = lagos({ day: "numeric", month: "short" });
const monthFmt = lagos({ month: "short", year: "numeric" });

/** A bucket's name in Lagos time: "09:00", "7 Dec", "w/c 1 Dec", "Dec 2026". */
export function bucketLabel(iso: string, bucket: Series["bucket"]): string {
  const d = new Date(iso);
  switch (bucket) {
    case "hour":
      return hourFmt.format(d);
    case "week":
      return `w/c ${dayFmt.format(d)}`;
    case "month":
      return monthFmt.format(d);
    default:
      return dayFmt.format(d);
  }
}
