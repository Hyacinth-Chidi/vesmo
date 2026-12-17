"use client";

import { useEffect, useState } from "react";
import AppLogo from "@/components/AppLogo";
import CountryFlag from "@/components/CountryFlag";
import { digits, getCountriesFor, getServicesIn, searchServices, type Service } from "@/lib/api";
import type { AppRow, CountryRow } from "@/lib/catalog";
import { useBuy } from "./useBuy";

type View = { kind: "home" } | { kind: "app"; slug: string; name: string } | { kind: "country"; slug: string; name: string; iso: string };
/** A row of the live list: a country (app view) or an app (country view). */
type Live = { slug: string; name: string; iso?: string; credits: number; inStock: boolean };

/** Lower case without accents, for matching what people type. */
const fold = (s: string) => s.normalize("NFKD").replace(/[̀-ͯ]/g, "").toLowerCase();
const price = (n: number) => `V ${digits(n)}`;

/** Where the panel opens: an app or a country by its API slug, with its display name when the caller knows it. */
export type PanelOpen = { app?: string; country?: string; name?: string };

function startView(open: PanelOpen | undefined, popular: AppRow[], countries: CountryRow[]): View {
  if (open?.app) return { kind: "app", slug: open.app, name: open.name ?? popular.find((a) => a.apiSlug === open.app)?.name ?? open.app };
  if (open?.country) {
    const c = countries.find((k) => k.apiSlug === open.country);
    return { kind: "country", slug: open.country, name: c?.name ?? open.country, iso: c?.iso ?? "" };
  }
  return { kind: "home" };
}

/**
 * Search an app or country, pick one, see live prices, buy. The popular apps
 * and countries come from the build, so the panel shows them before any request.
 */
export function BuyPanel({ popular, countries, open }: { popular: AppRow[]; countries: CountryRow[]; open?: PanelOpen }) {
  const [view, setView] = useState<View>(() => startView(open, popular, countries));
  const [q, setQ] = useState("");
  const [tab, setTab] = useState<"apps" | "countries">("apps");
  const [found, setFound] = useState<Service[]>([]);
  const [rows, setRows] = useState<Live[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [prices, setPrices] = useState<Record<string, number>>({});
  const { buy, busy } = useBuy((b) => setPrices((p) => ({ ...p, [`${b.service}/${b.country}`]: b.credits })));

  // The live list for the picked app or country.
  useEffect(() => {
    if (view.kind === "home") return;
    let live = true;
    const load =
      view.kind === "app"
        ? getCountriesFor(view.slug).then((r) => r?.map((c) => ({ slug: c.slug, name: c.name, iso: c.iso, credits: c.credits, inStock: c.in_stock })) ?? null)
        : getServicesIn(view.slug).then((r) => r?.map((s) => ({ slug: s.slug, name: s.name, credits: s.credits, inStock: s.in_stock })) ?? null);
    void load.then((r) => {
      if (!live) return;
      setRows(r);
      setFailed(r === null);
    });
    return () => {
      live = false;
    };
  }, [view, attempt]);

  // Apps from the whole catalog that match the search, after a short pause in typing.
  useEffect(() => {
    if (view.kind !== "home" || q.trim().length < 2) return;
    let live = true;
    const h = setTimeout(() => {
      void searchServices(q.trim()).then((r) => {
        if (live) setFound((r ?? []).filter((s) => s.in_stock));
      });
    }, 250);
    return () => {
      live = false;
      clearTimeout(h);
    };
  }, [q, view.kind]);

  function go(next: View) {
    setRows(null);
    setFailed(false);
    setQ("");
    setFound([]);
    setView(next);
  }

  const needle = fold(q.trim());
  const match = (name: string) => !needle || fold(name).includes(needle);

  if (view.kind !== "home") {
    const list = (rows ?? []).filter((r) => match(r.name));
    return (
      <section className="bp" aria-label="Buy a number">
        <div className="bp-head">
          <button type="button" className="bp-back" aria-label="Back" onClick={() => go({ kind: "home" })}>
            <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden>
              <path d="M10 3L5 8l5 5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
            </svg>
          </button>
          {view.kind === "app" ? <AppLogo slug={view.slug} name={view.name} size={30} /> : <CountryFlag iso={view.iso} size={28} />}
          <div>
            <h2 className="bp-title">{view.name}</h2>
            <p className="bp-sub">{view.kind === "app" ? "Pick a country" : "Pick an app"}</p>
          </div>
        </div>
        <Search value={q} onChange={setQ} placeholder={view.kind === "app" ? "Search a country" : "Search an app"} />
        {rows === null && !failed && <Skeleton />}
        {failed && (
          <p className="bp-note">
            Couldn&apos;t load prices.{" "}
            <button type="button" className="link-btn" onClick={() => setAttempt((n) => n + 1)}>
              Try again
            </button>
          </p>
        )}
        {rows !== null && list.length === 0 && <p className="bp-note">Nothing matches “{q.trim()}”.</p>}
        {list.length > 0 && (
          <ul className="bp-list">
            {list.map((r) => {
              const service = view.kind === "app" ? view.slug : r.slug;
              const country = view.kind === "app" ? r.slug : view.slug;
              const credits = prices[`${service}/${country}`] ?? r.credits;
              return (
                <li key={r.slug} className="bp-row">
                  {view.kind === "app" ? <CountryFlag iso={r.iso ?? ""} /> : <AppLogo slug={r.slug} name={r.name} size={28} />}
                  <span className="nm">{r.name}</span>
                  {r.inStock ? (
                    <button type="button" className="bp-buy num" disabled={busy} onClick={() => void buy({ service, country, credits })}>
                      Buy for {price(credits)}
                    </button>
                  ) : (
                    <span className="bp-out">Out of stock</span>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </section>
    );
  }

  const apps: { slug: string; name: string; from: number | null }[] = popular
    .filter((a) => match(a.name))
    .map((a) => ({ slug: a.apiSlug, name: a.name, from: a.credits }));
  for (const s of found) {
    if (!apps.some((a) => a.slug === s.slug)) apps.push({ slug: s.slug, name: s.name, from: s.from_credits });
  }
  const places = countries.filter((c) => match(c.name));

  return (
    <section className="bp" aria-label="Buy a number" data-tab={tab}>
      <h2 className="bp-title">Buy a number</h2>
      <Search
        value={q}
        onChange={(v) => {
          setQ(v);
          if (v.trim().length < 2) setFound([]);
        }}
        placeholder="Search an app, website or country"
      />
      <div className="bp-switch" role="group" aria-label="Show">
        <button type="button" aria-pressed={tab === "apps"} onClick={() => setTab("apps")}>
          Apps
        </button>
        <button type="button" aria-pressed={tab === "countries"} onClick={() => setTab("countries")}>
          Countries
        </button>
      </div>
      <div className="bp-apps">
        <div className="bp-label">
          <span>{needle ? "Apps" : "Popular apps"}</span>
          <span>Prices in vCredits</span>
        </div>
        {apps.length === 0 ? (
          <p className="bp-note">No app matches “{q.trim()}”.</p>
        ) : (
          <ul className="bp-list">
            {apps.map((a) => (
              <li key={a.slug}>
                <button type="button" className="bp-row" onClick={() => go({ kind: "app", slug: a.slug, name: a.name })}>
                  <AppLogo slug={a.slug} name={a.name} size={28} />
                  <span className="nm">{a.name}</span>
                  {a.from !== null && (
                    <>
                      <span className="from">from</span>
                      <span className="pr num">{price(a.from)}</span>
                    </>
                  )}
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
      <div className="bp-split" aria-hidden />
      <div className="bp-countries">
        <div className="bp-label">
          <span>Countries</span>
          <span>All {digits(countries.length)}</span>
        </div>
        {places.length === 0 ? (
          <p className="bp-note">No country matches “{q.trim()}”.</p>
        ) : (
          <ul className="bp-list">
            {places.map((c) => (
              <li key={c.apiSlug}>
                <button type="button" className="bp-row" onClick={() => go({ kind: "country", slug: c.apiSlug, name: c.name, iso: c.iso })}>
                  <CountryFlag iso={c.iso} />
                  <span className="nm">{c.name}</span>
                  <span className="from">from</span>
                  <span className="pr num">{price(c.credits)}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

function Search({ value, onChange, placeholder }: { value: string; onChange: (v: string) => void; placeholder: string }) {
  return (
    <label className="bp-search">
      <svg viewBox="0 0 20 20" width="18" height="18" aria-hidden>
        <circle cx="9" cy="9" r="6" fill="none" stroke="currentColor" strokeWidth="1.8" />
        <path d="M13.5 13.5L17 17" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
      </svg>
      <input type="search" value={value} onChange={(e) => onChange(e.target.value)} placeholder={placeholder} aria-label={placeholder} />
    </label>
  );
}

function Skeleton() {
  return (
    <ul className="bp-list" aria-hidden>
      {[0, 1, 2, 3].map((i) => (
        <li key={i} className="bp-row bp-skel">
          <span className="sk sk-dot" />
          <span className="sk sk-line" />
          <span className="sk sk-pill" />
        </li>
      ))}
    </ul>
  );
}

export default BuyPanel;
