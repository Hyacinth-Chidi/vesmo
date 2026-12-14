"use client";

import { useState, type FormEvent } from "react";
import { api, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { formatCredits, formatKobo, parseDecimal, toInput } from "@/lib/money";
import type { Pack, PackWarning, Settings } from "@/lib/types";
import { Badge, Button, Card, ErrorBanner, Field, PageHeader } from "@/components/ui";
import { ListSkeleton } from "@/components/Skeleton";

type Form = { id: number; name: string; credits: string; korapay: string; badge: string; active: boolean; play: boolean; playId: string; playPrice: string; sort: number };

const blank: Form = { id: 0, name: "", credits: "", korapay: "", badge: "", active: true, play: false, playId: "", playPrice: "", sort: 0 };

function toForm(p: Pack): Form {
  return {
    id: p.id, name: p.name, credits: String(p.credits), korapay: toInput(p.korapay_kobo, 2), badge: p.badge, active: p.active,
    play: p.play_product_id !== null, playId: p.play_product_id ?? "", playPrice: p.play_kobo == null ? "" : toInput(p.play_kobo, 2), sort: p.sort,
  };
}

/** Whole naira → kobo, or an error message. */
function wholeNaira(s: string): number | string {
  const v = parseDecimal(s, 2);
  if (v === null) return "Enter a price in naira";
  if (v % 100n !== 0n) return "Use whole naira (no kobo)";
  if (v < 10000n) return "At least ₦100";
  return Number(v);
}

function validate(f: Form): { body?: Record<string, unknown>; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  if (!f.name.trim()) errors.name = "Enter a name";
  const credits = parseDecimal(f.credits, 0);
  if (credits === null || credits <= 0n) errors.credits = "Whole credits, more than 0";
  const korapay = wholeNaira(f.korapay);
  if (typeof korapay === "string") errors.korapay = korapay;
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
      name: f.name.trim(), credits: Number(credits), korapay_kobo: korapay, badge: f.badge.trim(), sort: f.sort, active: f.active,
      play_product_id: f.play ? f.playId.trim() : null, play_kobo: f.play ? playKobo : null,
    },
  };
}

function PackForm({ initial, onDone, onCancel }: { initial: Form; onDone: () => void; onCancel: () => void }) {
  const [f, setF] = useState(initial);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [apiErr, setApiErr] = useState("");
  const [busy, setBusy] = useState(false);
  const set = (k: keyof Form) => (e: { target: { value: string; checked?: boolean; type?: string } }) =>
    setF((x) => ({ ...x, [k]: e.target.type === "checkbox" ? e.target.checked : e.target.value }));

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
        <Field label="Credits" error={errors.credits}><input className="input" inputMode="numeric" value={f.credits} onChange={set("credits")} /></Field>
        <Field label="Korapay price (₦)" hint="Whole naira, ₦100 or more" error={errors.korapay}>
          <input className="input" inputMode="numeric" value={f.korapay} onChange={set("korapay")} />
        </Field>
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

function warningText(w: PackWarning, creditValue?: number) {
  const net = formatKobo(Math.floor(w.net_kobo_per_credit_x100 / 100));
  const where = w.method === "play" ? "Google Play price" : "Korapay price";
  return `${where} nets ${net} per credit after fees — below your credit value of ${creditValue == null ? "?" : formatKobo(creditValue)}.`;
}

export default function PacksPage() {
  const { data, error, loading, reload } = useApi<{ packs: Pack[]; warnings: PackWarning[] }>("/packs");
  const settings = useApi<Settings>("/settings");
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
        <PackForm key={editing.id || "new"} initial={editing} onCancel={() => setEditing(null)}
          onDone={() => { setEditing(null); setOrder(null); reload(); }} />
      )}
      {!data && loading ? <ListSkeleton rows={4} /> : (
        <ul className="space-y-2">
          {packs.map((p, i) => {
            const ws = (data?.warnings ?? []).filter((w) => w.pack_id === p.id);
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
                  {formatCredits(p.credits)} · Korapay {formatKobo(p.korapay_kobo)}
                  {p.play_kobo != null && ` · Google Play ${formatKobo(p.play_kobo)} (${p.play_product_id})`}
                </p>
                {ws.map((w) => (
                  <p key={w.method} className="mt-1 text-sm text-[var(--amber)]">{warningText(w, settings.data?.credit_value_kobo)}</p>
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
