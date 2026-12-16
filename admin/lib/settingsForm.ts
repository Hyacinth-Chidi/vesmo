import { parseDecimal, toInput } from "./money";
import type { Settings } from "./types";

/** decimals: digits after the point for integer-unit numbers (0 = whole), or "text". parse overrides the plain decimal parser. */
export type FieldSpec = { key: keyof Settings; label: string; decimals: number | "text"; hint?: string; parse?: (s: string) => number | null };

const safe = (v: bigint | null) => (v === null || v > BigInt(Number.MAX_SAFE_INTEGER) ? null : Number(v));

function badNumber(decimals: number) {
  return decimals === 0 ? "Use a whole number" : `Use a number with at most ${decimals} decimals`;
}

/** Initial input text for each field. */
export function initialValues(specs: FieldSpec[], s: Settings): Record<string, string> {
  return Object.fromEntries(specs.map((f) => [f.key, f.decimals === "text" ? String(s[f.key] ?? "") : toInput(s[f.key] as number, f.decimals)]));
}

/** Parses each field; returns only changed values, or per-field errors. */
export function changedFields(specs: FieldSpec[], values: Record<string, string>, current: Settings) {
  const out: Record<string, number | string> = {};
  const errors: Record<string, string> = {};
  for (const f of specs) {
    const raw = values[f.key as string];
    if (raw === undefined) continue;
    if (f.decimals === "text") {
      const t = raw.trim();
      if (t !== (current[f.key] ?? "")) out[f.key as string] = t;
      continue;
    }
    const v = f.parse ? f.parse(raw) : safe(parseDecimal(raw, f.decimals));
    if (v === null) {
      errors[f.key as string] = badNumber(f.decimals);
      continue;
    }
    if (v !== current[f.key]) out[f.key as string] = v;
  }
  return { out, errors };
}
