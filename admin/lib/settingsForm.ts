import { parseDecimal } from "./money";
import type { Settings } from "./types";

export type FieldSpec = { key: keyof Settings; label: string; decimals: number; hint?: string };

function badNumber(decimals: number) {
  return decimals === 0 ? "Use a whole number" : `Use a number with at most ${decimals} decimals`;
}

/** Parses each field; returns only changed values, or per-field errors. */
export function changedFields(specs: FieldSpec[], values: Record<string, string>, current: Settings) {
  const out: Record<string, number> = {};
  const errors: Record<string, string> = {};
  for (const f of specs) {
    const raw = values[f.key as string];
    if (raw === undefined) continue;
    const v = parseDecimal(raw, f.decimals);
    if (v === null || v > BigInt(Number.MAX_SAFE_INTEGER)) {
      errors[f.key as string] = badNumber(f.decimals);
      continue;
    }
    if (Number(v) !== current[f.key]) out[f.key as string] = Number(v);
  }
  return { out, errors };
}

