"use client";

import { useState, type FormEvent } from "react";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { floorCents, formatCredits, formatIn, parseDecimal, parseMinor, styleFor, toInput } from "@/lib/money";
import type { Currencies, CurrencyRow, Floor, Pack, Settings } from "@/lib/types";
import { Badge, Button, Card, ErrorBanner, Field, PageHeader } from "@/components/ui";
import { ListSkeleton } from "@/components/Skeleton";

type Form = {
  id: number; name: string; credits: string; usd: string; usdTouched: boolean; fixed: Record<string, string>;
  prices: Record<string, number>; badge: string; active: boolean; play: boolean; playId: string; playPrice: string; sort: number;
};

const blank: Form = {
  id: 0, name: "", credits: "", usd: "", usdTouched: false, fixed: {}, prices: {}, badge: "", active: true,
  play: false, playId: "", playPrice: "", sort: 0,
};

function toForm(p: Pack): Form {
  return {
    id: p.id, name: p.name, credits: String(p.credits), usd: toInput(p.usd_cents, 2), usdTouched: true,
    fixed: Object.fromEntries(Object.entries(p.fixed).map(([code, v]) => [code, toInput(v, styleFor(code).digits)])),
    prices: p.prices, badge: p.badge, active: p.active,
    play: p.play_product_id !== null, playId: p.play_product_id ?? "", playPrice: p.play_kobo == null ? "" : toInput(p.play_kobo, 2), sort: p.sort,
  };
}

/** What a pack must cost in dollars to cover Korapay's and Google's fees on it, in cents. */
type FloorFn = (credits: number) => number | null;

function korapayFloor(s?: Settings): FloorFn {
  return (credits) => (s ? floorCents(credits, s.credit_value_usd6, s.korapay_fee_bp + s.google_external_fee_bp) : null);
}

function validate(f: Form): { body?: Record<string, unknown>; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  if (!f.name.trim()) errors.name = "Enter a name";
  const credits = parseDecimal(f.credits, 0);
  if (credits === null || credits <= 0n) errors.credits = "Whole credits, more than 0";
  const usd = parseMinor(f.usd, 2);
  if (!usd) errors.usd = "Enter a price in US dollars, like 4.99";
  const fixed: Record<string, number> = {};
  for (const [code, raw] of Object.entries(f.fixed)) {
    if (raw.trim() === "") continue;
    const v = parseMinor(raw, styleFor(code).digits);
    if (!v) errors[`fixed-${code}`] = "Enter a price above 0, or leave it empty";
    else fixed[code] = v;
  }
  let playKobo: number | null = null;
  if (f.play) {
    if (!f.playId.trim()) errors.playId = "Enter the Play product ID";
    const v = parseDecimal(f.playPrice, 2);
    if (v === null || v <= 0n) errors.playPrice = "Enter the Google Play price";
    else playKobo = Number(v);
  }
  if (Object.keys(errors).length) return { errors };
  return {
    errors,
    body: {
      name: f.name.trim(), credits: Number(credits), usd_cents: usd, fixed, badge: f.badge.trim(), sort: f.sort, active: f.active,
      play_product_id: f.play ? f.playId.trim() : null, play_kobo: f.play ? playKobo : null,
    },
  };
}

function PackForm({ initial, currencies, floor, onDone, onCancel }:
  { initial: Form; currencies: CurrencyRow[]; floor: FloorFn; onDone: () => void; onCancel: () => void }) {
  const [f, setF] = useState(initial);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [apiErr, setApiErr] = useState("");
  const [busy, setBusy] = useState(false);
  const set = (k: keyof Form) => (e: { target: { value: string; checked?: boolean; type?: string } }) =>
    setF((x) => ({ ...x, [k]: e.target.type === "checkbox" ? e.target.checked : e.target.value }));
  // A new pack's price follows its fee floor until the owner types a price.
  const setCredits = (e: { target: { value: string } }) => setF((x) => {
    if (x.usdTouched) return { ...x, credits: e.target.value };
    const c = parseDecimal(e.target.value, 0);
    const fc = c !== null && c > 0n && c <= BigInt(Number.MAX_SAFE_INTEGER) ? floor(Number(c)) : null;
    return { ...x, credits: e.target.value, usd: fc === null ? "" : toInput(fc, 2) };
  });
  const credits = Number(parseDecimal(f.credits, 0) ?? 0n);
  const fc = credits > 0 ? floor(credits) : null;

  async function save(e: FormEvent) {
    e.preventDefault();
    const { body, errors } = validate(f);
    setErrors(errors);
    setApiErr("");
    if (!body) return;
    setBusy(true);
    try {
      await api(f.id ? `/packs/${f.id}` : "/packs", { method: f.id ? "PUT" : "POST", body });
      onDone();
    } catch (err) {
      setApiErr((err as ApiError).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card className="mb-4">
      <h2 className="mb-3 font-semibold">{f.id ? `Edit ${initial.name}` : "New pack"}</h2>
      <form onSubmit={save} className="grid gap-3 sm:grid-cols-2">
        <Field label="Name" error={errors.name}><input className="input" value={f.name} onChange={set("name")} /></Field>
        <Field label="Credits" error={errors.credits}><input className="input" inputMode="numeric" value={f.credits} onChange={setCredits} /></Field>
        <Field label="Price ($)" hint={fc !== null ? `Covers fees from ${formatIn(fc, "USD")}` : "What customers pay in US dollars"} error={errors.usd}>
          <input className="input" inputMode="decimal" value={f.usd}
            onChange={(e) => setF((x) => ({ ...x, usd: e.target.value, usdTouched: true }))} />
        </Field>
        {currencies.map((c) => (
          <Field key={c.code} label={`Fixed price (${c.symbol})`} error={errors[`fixed-${c.code}`]}
            hint={f.prices[c.code] != null ? `Customers pay ${formatIn(f.prices[c.code], c.code)}` : "Empty: worked out from the dollar price"}>
            <input className="input" inputMode="decimal" placeholder="Automatic" value={f.fixed[c.code] ?? ""}
              onChange={(e) => setF((x) => ({ ...x, fixed: { ...x.fixed, [c.code]: e.target.value } }))} />
          </Field>
        ))}
        <Field label="Badge" hint='Optional, e.g. "Best value"'><input className="input" maxLength={30} value={f.badge} onChange={set("badge")} /></Field>
        <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={f.active} onChange={set("active")} />On sale</label>
        <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={f.play} onChange={set("play")} />Also sell on Google Play</label>
        {f.play && (
          <>
            <Field label="Play product ID" hint="Exactly as created in Play Console" error={errors.playId}>
              <input className="input" value={f.playId} onChange={set("playId")} />
            </Field>
            <Field label="Google Play price (₦)" hint="The price set in Play Console" error={errors.playPrice}>
              <input className="input" inputMode="decimal" value={f.playPrice} onChange={set("playPrice")} />
            </Field>
          </>
        )}
        {apiErr && <p role="alert" className="sm:col-span-2 text-sm text-[var(--red)]">{apiErr}</p>}
        <div className="sm:col-span-2 flex gap-2">
          <Button type="submit" variant="primary" busy={busy}>Save pack</Button>
          <Button onClick={onCancel}>Cancel</Button>
        </div>
      </form>
    </Card>
  );
}

function warningText(f: Floor) {
  const where = f.method === "play" ? "Google Play price" : "Korapay price";
  return `${where} in ${f.currency} is below its fee floor: ${formatIn(f.price_minor, f.currency)} is under ${formatIn(f.floor_minor, f.currency)}.`;
}

/** "$4.99 · KSh 680.00 · ₦7,900.00": the dollar price, then what customers pay elsewhere. */
function priceList(p: Pack): string {
  const others = Object.keys(p.prices).filter((c) => c !== "USD").sort();
  return [formatIn(p.usd_cents, "USD"), ...others.map((c) => formatIn(p.prices[c], c))].join(" · ");
}

export default function PacksPage() {
  const { data, error, loading, reload } = useApi<{ packs: Pack[]; floors: Floor[] }>("/packs");
  const settings = useApi<Settings>("/settings");
  const cur = useApi<Currencies>("/currencies");
  // Fixed prices are typed per enabled currency; the dollar price is the "Price ($)" field.
  const local = (cur.data?.currencies ?? []).filter((c) => c.enabled && c.code !== "USD");
  const floor = korapayFloor(settings.data);
  const [editing, setEditing] = useState<Form | null>(null);
  const [order, setOrder] = useState<Pack[] | null>(null);
  const [orderMsg, setOrderMsg] = useState("");
  const [busy, setBusy] = useState(false);
  const packs = order ?? data?.packs ?? [];

  const move = (i: number, d: number) => {
    const next = [...packs];
    [next[i], next[i + d]] = [next[i + d], next[i]];
    setOrder(next);
  };

  async function saveOrder() {
    setBusy(true);
    setOrderMsg("");
    try {
      await api("/packs/order", { method: "PUT", body: { ids: packs.map((p) => p.id) } });
      setOrder(null);
      reload();
    } catch (e) {
      setOrderMsg((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <PageHeader title="Credit packs" actions={!editing && <Button variant="primary" onClick={() => setEditing(blank)}>New pack</Button>} />
      <ErrorBanner error={error} onRetry={reload} />
      {editing && (
        <PackForm key={editing.id || "new"} initial={editing} currencies={local} floor={floor} onCancel={() => setEditing(null)}
          onDone={() => { setEditing(null); setOrder(null); reload(); }} />
      )}
      {!data && loading ? <ListSkeleton rows={4} /> : (
        <ul className="space-y-2">
          {packs.map((p, i) => {
            const below = (data?.floors ?? []).filter((x) => x.pack_id === p.id && x.below);
            const fc = floor(p.credits);
            return (
              <li key={p.id} className={`rounded-xl bg-[var(--card)] p-4 ring-1 ring-[var(--line)] ${p.active ? "" : "opacity-60"}`}>
                <div className="flex flex-wrap items-center gap-2">
                  <b>{p.name}</b>
                  {p.badge && <Badge tone="blue">{p.badge}</Badge>}
                  {!p.active && <Badge tone="grey">off sale</Badge>}
                  <span className="ml-auto flex gap-1">
                    <Button aria-label={`Move ${p.name} up`} disabled={i === 0} onClick={() => move(i, -1)}>↑</Button>
                    <Button aria-label={`Move ${p.name} down`} disabled={i === packs.length - 1} onClick={() => move(i, 1)}>↓</Button>
                    <Button onClick={() => setEditing(toForm(p))}>Edit</Button>
                  </span>
                </div>
                <p className="mt-1 text-sm">
                  {formatCredits(p.credits)} · {priceList(p)}
                  {p.play_kobo != null && ` · Google Play ${formatIn(p.play_kobo, "NGN")} (${p.play_product_id})`}
                </p>
                {fc !== null && <p className="mt-0.5 text-xs text-[var(--muted)]">Covers fees from {formatIn(fc, "USD")}</p>}
                {below.map((x) => (
                  <p key={`${x.method}-${x.currency}`} className="mt-1 text-sm text-[var(--amber)]">{warningText(x)}</p>
                ))}
              </li>
            );
          })}
          {data && packs.length === 0 && <li className="py-8 text-center text-sm text-[var(--muted)]">No packs yet. Create one to start selling credits.</li>}
        </ul>
      )}
      {order && (
        <div className="mt-4 flex items-center gap-3">
          <Button variant="primary" busy={busy} onClick={saveOrder}>Save order</Button>
          <Button onClick={() => setOrder(null)}>Undo</Button>
          {orderMsg && <span role="alert" className="text-sm text-[var(--red)]">{orderMsg}</span>}
        </div>
      )}
    </>
  );
}
