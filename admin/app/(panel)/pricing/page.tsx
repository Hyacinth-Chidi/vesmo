"use client";

import { useEffect, useState, type ChangeEvent, type FormEvent } from "react";
import { api, apiBlob, ApiError } from "@/lib/api";
import { useApi } from "@/lib/hooks";
import { formatBP, formatCredits, formatDate, formatKobo, parseDecimal } from "@/lib/money";
import { changedFields, initialValues, type FieldSpec } from "@/lib/settingsForm";
import type { FXEntry, Markup, ServiceItem, Settings } from "@/lib/types";
import ConfirmAction from "@/components/ConfirmAction";
import { Button, Card, ErrorBanner, Field, PageHeader } from "@/components/ui";
import { FormSkeleton, ListSkeleton } from "@/components/Skeleton";

const PRICE_FIELDS: FieldSpec[] = [
  { key: "fx_kobo_per_usd", label: "Exchange rate (₦ per $1)", decimals: 2, hint: "What one US dollar costs you in naira." },
  { key: "credit_value_kobo", label: "Credit value for pricing (₦ per credit)", decimals: 2, hint: "Set it at or below your cheapest credit after the biggest pack discount." },
  { key: "default_markup_bp", label: "Default markup (%)", decimals: 2 },
  { key: "min_price_credits", label: "Minimum price (credits)", decimals: 0 },
  { key: "min_success_rate_bp", label: "Minimum success rate (%)", decimals: 2, hint: "Countries below this are hidden. 0 shows everything." },
];

function PricesForm({ s, onSaved }: { s: Settings; onSaved: (n: Settings) => void }) {
  const [values, setValues] = useState<Record<string, string>>(() => initialValues(PRICE_FIELDS, s));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  async function save(e: FormEvent) {
    e.preventDefault();
    const { out, errors } = changedFields(PRICE_FIELDS, values, s);
    setErrors(errors);
    setMsg(null);
    if (Object.keys(errors).length > 0) return;
    if (Object.keys(out).length === 0) {
      setMsg({ ok: true, text: "Nothing changed." });
      return;
    }
    setBusy(true);
    try {
      const n = await api<Settings>("/settings", { method: "PUT", body: out });
      const cheaper = n.warning_credits_bought_cheaper;
      setMsg({ ok: true, text: cheaper ? `Prices updated. Customers hold ${formatCredits(cheaper)} bought at the old, lower value.` : "Prices updated." });
      onSaved(n);
    } catch (err) {
      setMsg({ ok: false, text: (err as ApiError).message });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <h2 className="mb-3 font-semibold">Prices</h2>
      <form onSubmit={save} className="grid gap-3 sm:grid-cols-2">
        {PRICE_FIELDS.map((f) => (
          <Field key={f.key} label={f.label} hint={f.hint} error={errors[f.key as string]}>
            <input className="input" inputMode="decimal" value={values[f.key as string]}
              onChange={(e) => setValues((v) => ({ ...v, [f.key]: e.target.value }))} />
          </Field>
        ))}
        <div className="sm:col-span-2 flex flex-wrap items-center gap-3">
          <Button type="submit" variant="primary" busy={busy}>Save prices</Button>
          {msg && <p role="status" className={`text-sm ${msg.ok ? "text-[var(--green)]" : "text-[var(--red)]"}`}>{msg.text}</p>}
        </div>
      </form>
    </Card>
  );
}

function FXHistory({ version }: { version: number }) {
  const { data } = useApi<{ history: FXEntry[] }>(`/fx-history?limit=20&v=${version}`);
  return (
    <Card>
      <h2 className="mb-2 font-semibold">Exchange-rate history</h2>
      {!data ? <ListSkeleton rows={3} columns={3} /> : data.history.length === 0 ? <p className="text-sm text-[var(--muted)]">No changes yet.</p> : (
        <ul className="space-y-1 text-sm">
          {data.history.map((h, i) => (
            <li key={i} className="flex justify-between gap-3"><span>{formatKobo(h.fx_kobo_per_usd)} per $1</span><span className="text-[var(--muted)]">{formatDate(h.at)}</span></li>
          ))}
        </ul>
      )}
    </Card>
  );
}

function ServiceSearch({ label, onPick, action }: { label: string; onPick: (s: ServiceItem) => void; action: (s: ServiceItem) => string }) {
  const [text, setText] = useState("");
  const [query, setQuery] = useState<string | null>(null);
  const { data } = useApi<{ services: ServiceItem[] }>(query === null ? null : `/services?limit=10&q=${encodeURIComponent(query)}`);
  return (
    <div>
      <form onSubmit={(e) => { e.preventDefault(); setQuery(text.trim()); }} className="flex gap-2">
        <input className="input min-w-0" aria-label={label} placeholder="Search services" value={text} onChange={(e) => setText(e.target.value)} />
        <Button type="submit">Search</Button>
      </form>
      {data && (
        <ul className="mt-2 space-y-1 text-sm">
          {data.services.map((s) => (
            <li key={s.slug} className="flex items-center justify-between gap-2">
              <span>{s.name} <span className="text-[var(--muted)]">({s.slug})</span></span>
              <Button onClick={() => onPick(s)} aria-label={action(s)}>Add</Button>
            </li>
          ))}
          {data.services.length === 0 && <li className="text-[var(--muted)]">No services match.</li>}
        </ul>
      )}
    </div>
  );
}

function Markups({ onChange }: { onChange: () => void }) {
  const { data, error, reload } = useApi<{ markups: Markup[] }>("/markups");
  const [adding, setAdding] = useState<ServiceItem | null>(null);
  const [value, setValue] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  async function save() {
    const bp = parseDecimal(value, 2);
    if (bp === null) {
      setErr("Use a number with at most 2 decimals");
      return;
    }
    setBusy(true);
    setErr("");
    try {
      await api(`/markups/${encodeURIComponent(adding!.slug)}`, { method: "PUT", body: { markup_bp: Number(bp) } });
      setAdding(null);
      setValue("");
      reload();
      onChange();
    } catch (e) {
      setErr((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <h2 className="mb-1 font-semibold">Per-service markups</h2>
      <p className="mb-3 text-sm text-[var(--muted)]">Override the default markup for one service.</p>
      <ErrorBanner error={error} onRetry={reload} />
      <ul className="mb-3 space-y-1 text-sm">
        {data?.markups.map((m) => (
          <li key={m.product} className="flex items-center justify-between gap-2">
            <span>{m.product} — {formatBP(m.markup_bp)}</span>
            <ConfirmAction label="Remove" title={`Remove the markup for ${m.product}?`} confirmLabel="Remove"
              body="This service goes back to the default markup."
              onConfirm={async () => { await api(`/markups/${encodeURIComponent(m.product)}`, { method: "DELETE" }); reload(); onChange(); }} />
          </li>
        ))}
        {data && data.markups.length === 0 && <li className="text-[var(--muted)]">None — every service uses the default.</li>}
      </ul>
      {adding ? (
        <div className="space-y-2">
          <Field label={`Markup for ${adding.name} (%)`} error={err || undefined}>
            <input className="input" inputMode="decimal" value={value} onChange={(e) => setValue(e.target.value)} />
          </Field>
          <div className="flex gap-2">
            <Button variant="primary" busy={busy} onClick={save}>Save markup</Button>
            <Button onClick={() => setAdding(null)}>Cancel</Button>
          </div>
        </div>
      ) : (
        <ServiceSearch label="Find a service" onPick={setAdding} action={(s) => `Set markup for ${s.name}`} />
      )}
    </Card>
  );
}

function Popular() {
  const { data, error, reload } = useApi<{ services: ServiceItem[] }>("/services?popular=1&limit=50");
  const [list, setList] = useState<ServiceItem[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");
  const items = list ?? data?.services ?? [];

  const move = (i: number, d: number) => {
    const next = [...items];
    [next[i], next[i + d]] = [next[i + d], next[i]];
    setList(next);
  };

  async function save() {
    setBusy(true);
    setMsg("");
    try {
      await api("/popular", { method: "PUT", body: { services: items.map((s) => s.slug) } });
      setMsg("Saved.");
      setList(null);
      reload();
    } catch (e) {
      setMsg((e as ApiError).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <h2 className="mb-1 font-semibold">Popular services</h2>
      <p className="mb-3 text-sm text-[var(--muted)]">Shown first in the app, in this order.</p>
      <ErrorBanner error={error} onRetry={reload} />
      <ol className="mb-3 space-y-1 text-sm">
        {items.map((s, i) => (
          <li key={s.slug} className="flex items-center gap-2">
            <span className="w-6 text-[var(--muted)]">{i + 1}.</span>
            <span className="flex-1">{s.name}</span>
            <Button aria-label={`Move ${s.name} up`} disabled={i === 0} onClick={() => move(i, -1)}>↑</Button>
            <Button aria-label={`Move ${s.name} down`} disabled={i === items.length - 1} onClick={() => move(i, 1)}>↓</Button>
            <Button aria-label={`Remove ${s.name}`} onClick={() => setList(items.filter((x) => x.slug !== s.slug))}>✕</Button>
          </li>
        ))}
      </ol>
      <ServiceSearch label="Add a popular service" action={(s) => `Add ${s.name} to popular`}
        onPick={(s) => setList(items.some((x) => x.slug === s.slug) ? items : [...items, s])} />
      <div className="mt-3 flex items-center gap-3">
        <Button variant="primary" busy={busy} onClick={save}>Save popular list</Button>
        {msg && <span role="status" className="text-sm text-[var(--muted)]">{msg}</span>}
      </div>
    </Card>
  );
}

const LOGO_TYPES = ["image/png", "image/webp", "image/svg+xml"];
const LOGO_MAX = 256 * 1024;

function LogoPreview({ slug, version }: { slug: string; version: number }) {
  const [url, setUrl] = useState<string | null | undefined>(undefined);
  useEffect(() => {
    let live = true;
    let made: string | null = null;
    apiBlob(`/services/${encodeURIComponent(slug)}/logo?v=${version}`)
      .then((b) => {
        if (!live) return;
        made = b ? URL.createObjectURL(b) : null;
        setUrl(made);
      })
      .catch(() => live && setUrl(null));
    return () => {
      live = false;
      if (made) URL.revokeObjectURL(made);
    };
  }, [slug, version]);
  if (url === undefined) return <div className="h-12 w-12 rounded-xl bg-[var(--line)]" aria-hidden />;
  if (url === null) return <div className="grid h-12 w-12 place-items-center rounded-xl bg-[var(--line)] text-lg font-semibold">{slug.slice(0, 1).toUpperCase()}</div>;
  // eslint-disable-next-line @next/next/no-img-element -- a local blob preview, not a page asset
  return <img src={url} alt="" className="h-12 w-12 rounded-xl object-cover" />;
}

function Logos() {
  const [svc, setSvc] = useState<ServiceItem | null>(null);
  const [version, setVersion] = useState(0);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  function choose(s: ServiceItem) {
    setSvc(s);
    setMsg(null);
  }

  async function upload(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file || !svc) return;
    if (!LOGO_TYPES.includes(file.type)) return setMsg({ ok: false, text: "Upload a PNG, WebP or SVG image." });
    if (file.size > LOGO_MAX) return setMsg({ ok: false, text: "The logo must be 256 KB or smaller." });
    setBusy(true);
    setMsg(null);
    try {
      await api(`/services/${encodeURIComponent(svc.slug)}/logo`, { method: "PUT", file });
      setSvc({ ...svc, logo_source: "upload" });
      setVersion((v) => v + 1);
      setMsg({ ok: true, text: "Logo uploaded." });
    } catch (err) {
      setMsg({ ok: false, text: (err as ApiError).message });
    } finally {
      setBusy(false);
    }
  }

  const source = svc?.logo_source === "upload" ? "Your upload"
    : svc?.logo_source === "bundled" ? "From the free icon set"
    : "No logo yet — the app shows a letter tile";

  return (
    <Card>
      <h2 className="mb-1 font-semibold">App logos</h2>
      <p className="mb-3 text-sm text-[var(--muted)]">Apps use the free icon set where it has a logo. Upload your own to replace it or to fill a gap (PNG, WebP or SVG, square, up to 256 KB).</p>
      {svc && (
        <div className="mb-3 space-y-2">
          <div className="flex items-center gap-3">
            <LogoPreview slug={svc.slug} version={version} />
            <div>
              <p className="font-medium">{svc.name}</p>
              <p className="text-sm text-[var(--muted)]">{source}</p>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <label className={`btn ${busy ? "opacity-60" : ""}`}>
              {busy ? "Uploading…" : "Upload logo"}
              <input type="file" className="sr-only" aria-label="Upload logo" accept={LOGO_TYPES.join(",")} disabled={busy} onChange={upload} />
            </label>
            {svc.logo_source === "upload" && (
              <ConfirmAction label="Remove upload" title={`Remove the uploaded logo for ${svc.name}?`} confirmLabel="Remove"
                body="The app goes back to the free icon set's logo, or a letter tile if it has none."
                onConfirm={async () => {
                  const r = await api<{ logo_source: ServiceItem["logo_source"] }>(`/services/${encodeURIComponent(svc.slug)}/logo`, { method: "DELETE" });
                  setSvc({ ...svc, logo_source: r.logo_source });
                  setVersion((v) => v + 1);
                  setMsg({ ok: true, text: "Upload removed." });
                }} />
            )}
            <Button onClick={() => setSvc(null)}>Done</Button>
          </div>
        </div>
      )}
      {msg && <p role="status" className={`mb-2 text-sm ${msg.ok ? "text-[var(--green)]" : "text-[var(--red)]"}`}>{msg.text}</p>}
      {!svc && <ServiceSearch label="Find an app for its logo" onPick={choose} action={(s) => `Choose ${s.name}`} />}
    </Card>
  );
}

export default function PricingPage() {
  const { data, error, loading, reload } = useApi<Settings>("/settings");
  const [version, setVersion] = useState(0);
  return (
    <>
      <PageHeader title="Pricing" />
      <ErrorBanner error={error} onRetry={reload} />
      {!data ? loading && <FormSkeleton fields={3} /> : (
        <div className="grid gap-4 lg:grid-cols-2">
          <PricesForm s={data} onSaved={() => { reload(); setVersion((v) => v + 1); }} />
          <FXHistory version={version} />
          <Markups onChange={() => setVersion((v) => v + 1)} />
          <Popular />
          <Logos />
        </div>
      )}
    </>
  );
}
