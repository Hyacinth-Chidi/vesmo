"use client";

import { useState, type FormEvent } from "react";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { formatBP, formatMinor, parseDecimal, parseMinor, parsePercentToBP, toInput, type MoneyStyle } from "@/lib/money";
import type { Currencies, CurrencyRow } from "@/lib/types";
import { ListSkeleton } from "@/components/Skeleton";
import { Button, ErrorBanner, Field } from "@/components/ui";

const DAY = 86_400_000;

/** A rate (minor units per $1 × 10⁴) in major units: "₦1,500.00", "₦1,534.2567". */
function rateText(rateE4: number, st: MoneyStyle): string {
  if (rateE4 % 10_000 === 0) return formatMinor(rateE4 / 10_000, st);
  return formatMinor(rateE4, { ...st, digits: st.digits + 4 }).replace(/0+$/, "");
}

/** How old the rate in use is, or that it is pinned. */
function ageText(c: CurrencyRow): string {
  if (c.code === "USD") return "";
  if (c.pinned_rate_e4) return "Pinned";
  if (!c.rate_at) return "";
  const days = Math.max(0, Math.floor((Date.now() - Date.parse(c.rate_at)) / DAY));
  if (days === 0) return "Updated today";
  return days === 1 ? "1 day old" : `${days} days old`;
}

const badNumber = (decimals: number) => (decimals === 0 ? "Use a whole number" : `Use a number with at most ${decimals} decimals`);
const safe = (v: bigint | null) => (v === null || v > BigInt(Number.MAX_SAFE_INTEGER) ? null : Number(v));

type Values = { margin: string; step: string; min: string; pinned: string };

/** The fields that changed, as the API wants them, or the errors to show. */
function changes(c: CurrencyRow, v: Values) {
  const out: Record<string, number | null> = {};
  const errors: Partial<Record<keyof Values, string>> = {};
  const margin = parsePercentToBP(v.margin);
  if (margin === null) errors.margin = badNumber(2);
  else if (margin !== c.margin_bp) out.margin_bp = margin;
  const step = parseMinor(v.step, c.digits);
  if (step === null) errors.step = badNumber(c.digits);
  else if (step === 0) errors.step = "Use a step above 0";
  else if (step !== c.step_minor) out.step_minor = step;
  const min = parseMinor(v.min, c.digits);
  if (min === null) errors.min = badNumber(c.digits);
  else if (min !== c.min_minor) out.min_minor = min;
  if (c.code !== "USD") {
    const digits = c.digits + 4;
    const pinned = v.pinned.trim() === "" ? null : safe(parseDecimal(v.pinned, digits));
    if (v.pinned.trim() !== "" && pinned === null) errors.pinned = badNumber(digits);
    else if (pinned === 0) errors.pinned = "Use a rate above 0";
    else if (pinned !== c.pinned_rate_e4) out.pinned_rate_e4 = pinned;
  }
  return { out, errors };
}

function Switch({ on, label, busy, onToggle }: { on: boolean; label: string; busy: boolean; onToggle: () => void }) {
  return (
    <button type="button" role="switch" aria-checked={on} aria-label={label} disabled={busy} onClick={onToggle}
      className={`relative h-6 w-10 shrink-0 rounded-full transition-colors duration-200 disabled:opacity-60 ${on ? "bg-[#e8e8e8]" : "bg-[#2a2a2a]"}`}>
      <span aria-hidden="true"
        className={`absolute top-0.5 left-0.5 size-5 rounded-full transition-transform duration-300 ease-[cubic-bezier(0.34,1.36,0.64,1)] motion-reduce:transition-none ${on ? "translate-x-4 bg-[#0d0d0d]" : "translate-x-0 bg-[#777]"}`} />
    </button>
  );
}

function CurrencyItem({ c, onSaved }: { c: CurrencyRow; onSaved: () => void }) {
  const st = { symbol: c.symbol, digits: c.digits };
  const fresh = (): Values => ({
    margin: toInput(c.margin_bp, 2), step: toInput(c.step_minor, c.digits), min: toInput(c.min_minor, c.digits),
    pinned: c.pinned_rate_e4 ? toInput(c.pinned_rate_e4, c.digits + 4) : "",
  });
  const [editing, setEditing] = useState(false);
  const [values, setValues] = useState<Values>(fresh);
  const [errors, setErrors] = useState<Partial<Record<keyof Values, string>>>({});
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const rate = c.pinned_rate_e4 ?? c.rate_e4;
  const age = ageText(c);

  async function put(body: Record<string, unknown>): Promise<boolean> {
    setBusy(true);
    setErr(null);
    try {
      await api(`/currencies/${c.code}`, { method: "PUT", body });
      onSaved();
      return true;
    } catch (e) {
      setErr((e as ApiError).message);
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function save(e: FormEvent) {
    e.preventDefault();
    const { out, errors } = changes(c, values);
    setErrors(errors);
    if (Object.keys(errors).length > 0) return;
    if (Object.keys(out).length === 0 || (await put(out))) setEditing(false);
  }

  function toggleEdit() {
    setValues(fresh());
    setErrors({});
    setErr(null);
    setEditing((x) => !x);
  }

  const set = (k: keyof Values) => (e: { target: { value: string } }) => setValues((v) => ({ ...v, [k]: e.target.value }));

  return (
    <li data-currency={c.code} className="border-b border-[var(--line)] py-3.5 last:border-0">
      <div className="flex items-center gap-4">
        <div className="w-20 shrink-0">
          <p className="font-semibold">{c.code}</p>
          <p className="text-xs text-[var(--muted)]">{c.symbol}</p>
        </div>
        <div className="min-w-0 flex-1">
          <p className="text-sm">
            {c.code === "USD" ? "Base currency" : rate > 0 ? `${rateText(rate, st)} per $1` : "No rate yet"}
          </p>
          <p className="flex flex-wrap gap-x-3 text-xs text-[var(--muted)]">
            {age && <span className={c.stale ? "font-medium text-[var(--amber)]" : undefined}>{age}</span>}
            <span>{formatBP(c.margin_bp)} margin</span>
          </p>
        </div>
        <Button aria-label={`Edit ${c.code}`} aria-expanded={editing} onClick={toggleEdit}>Edit</Button>
        <Switch on={c.enabled} label={`Sell in ${c.code}`} busy={busy} onToggle={() => void put({ enabled: !c.enabled })} />
      </div>
      {err && <p role="alert" className="mt-2 text-sm text-[var(--red)]">{err}</p>}
      {editing && (
        <form onSubmit={save} className="mt-3 grid gap-3 sm:grid-cols-2">
          <Field label="Margin (%)" hint="Covers what you lose converting to dollars." error={errors.margin}>
            <input className="input" inputMode="decimal" value={values.margin} onChange={set("margin")} />
          </Field>
          <Field label={`Rounding step (${c.symbol})`} hint="Prices round up to a multiple of this." error={errors.step}>
            <input className="input" inputMode="decimal" value={values.step} onChange={set("step")} />
          </Field>
          <Field label={`Minimum charge (${c.symbol})`} hint="Korapay's smallest charge in this currency." error={errors.min}>
            <input className="input" inputMode="decimal" value={values.min} onChange={set("min")} />
          </Field>
          {c.code !== "USD" && (
            <Field label={`Pinned rate (${c.symbol} per $1)`} hint="Leave empty to use the daily rate." error={errors.pinned}>
              <input className="input" inputMode="decimal" value={values.pinned} onChange={set("pinned")} />
            </Field>
          )}
          <div className="flex gap-2 sm:col-span-2">
            <Button type="submit" variant="primary" busy={busy} aria-label={`Save ${c.code}`}>Save</Button>
            <Button onClick={() => setEditing(false)}>Cancel</Button>
          </div>
        </form>
      )}
    </li>
  );
}

/** Settings → Currencies: what customers pay in, at which rate, margin and rounding. */
export default function CurrenciesSection() {
  const { data, error, reload } = useApi<Currencies>("/currencies");
  return (
    <div>
      <ErrorBanner error={error} onRetry={reload} />
      {!data ? <ListSkeleton rows={9} columns={3} /> : (
        <>
          <p className="text-xs text-[#6f6f6f]">
            Customers in a country whose currency is off pay in US dollars. Switch a currency on only once Korapay collects it for your account.
          </p>
          <ul className="mt-2">
            {data.currencies.map((c) => <CurrencyItem key={c.code} c={c} onSaved={reload} />)}
          </ul>
          <p className="mt-4 text-xs text-[#6f6f6f]">
            Rates update once a day.{" "}
            <a href={data.source.url} target="_blank" rel="noopener noreferrer" className="underline underline-offset-2 hover:text-[var(--text)]">
              Rates by {data.source.name}
            </a>
          </p>
        </>
      )}
    </div>
  );
}
