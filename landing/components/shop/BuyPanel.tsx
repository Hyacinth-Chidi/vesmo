"use client";

import { useEffect, useMemo, useState } from "react";
import AppLogo from "@/components/AppLogo";
import CountryFlag from "@/components/CountryFlag";
import { digits, getAllApps, getCountriesFor, getPacks, getServicesIn, searchServices, type ListedApp, type PackList, type Service } from "@/lib/api";
import { countryFromTimeZone, creditEquivalent, visitorTimeZone } from "@/lib/currency";
import type { AppRow, CountryRow } from "@/lib/catalog";
import { useLivePrices } from "@/lib/livePrices";
import { useBuy } from "./useBuy";

type View =
  | { kind: "home" }
  | { kind: "all-apps" }
  | { kind: "all-countries" }
  | { kind: "app"; slug: string; name: string }
  | { kind: "country"; slug: string; name: string; iso: string };
/** A row of the live list: a country (app view) or an app (country view). */
type Live = { slug: string; name: string; iso?: string; credits: number; inStock: boolean };

/** Lower case without accents, for matching what people type. */
const fold = (s: string) => s.normalize("NFKD").replace(/[̀-ͯ]/g, "").toLowerCase();
const price = (n: number) => `V ${digits(n)}`;
/** How many countries the panel lists before anyone searches or asks for all of them. */
const TOP_COUNTRIES = 8;
type Equivalent = ((credits: number) => string) | null;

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
 * and countries come from the build, so the panel shows them before any request,
 * and their prices change to today's once the server answers.
 * `localPrices` (the homepage) adds what each price is worth in the visitor's money.
 */
export function BuyPanel({ popular, countries, open, localPrices = false }: { popular: AppRow[]; countries: CountryRow[]; open?: PanelOpen; localPrices?: boolean }) {
  const [view, setView] = useState<View>(() => startView(open, popular, countries));
  const [q, setQ] = useState("");
  const [tab, setTab] = useState<"apps" | "countries">("apps");
  const [found, setFound] = useState<Service[]>([]);
  const [rows, setRows] = useState<Live[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [prices, setPrices] = useState<Record<string, number>>({});
  const [allApps, setAllApps] = useState<ListedApp[] | null>(null);
  const [allFailed, setAllFailed] = useState(false);
  const [packs, setPacks] = useState<PackList | null>(null);
  const eq = useMemo<Equivalent>(() => creditEquivalent(packs), [packs]);
  const live = useLivePrices();
  const appFrom = (slug: string, built: number) => live?.app(slug) ?? built;
  const countryFrom = (slug: string, built: number) => live?.country(slug) ?? built;
  const { buy, busy } = useBuy((b) => setPrices((p) => ({ ...p, [`${b.service}/${b.country}`]: b.credits })));

  // The visitor's packs, for "≈ ₦15" under each price.
  useEffect(() => {
    if (!localPrices) return;
    let live = true;
    void getPacks(countryFromTimeZone(visitorTimeZone())).then((p) => live && setPacks(p));
    return () => {
      live = false;
    };
  }, [localPrices]);

  // Every app, from the file written at build time, the first time someone asks.
  useEffect(() => {
    if (view.kind !== "all-apps" || allApps !== null) return;
    let live = true;
    void getAllApps().then((r) => {
      if (!live) return;
      setAllApps(r);
      setAllFailed(r === null);
    });
    return () => {
      live = false;
    };
  }, [view.kind, allApps, attempt]);

  // The live list for the picked app or country.
  useEffect(() => {
    if (view.kind !== "app" && view.kind !== "country") return;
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

  if (view.kind === "all-apps" || view.kind === "all-countries") {
    const appsView = view.kind === "all-apps";
    const items = appsView
      ? (allApps ?? []).filter((a) => match(a.name)).map((a) => ({ key: a.slug, name: a.name, from: appFrom(a.slug, a.from), pick: (): View => ({ kind: "app", slug: a.slug, name: a.name }), mark: <AppLogo slug={a.slug} name={a.name} size={28} lazy /> }))
      : [...countries].sort((a, b) => a.name.localeCompare(b.name)).filter((c) => match(c.name)).map((c) => ({ key: c.apiSlug, name: c.name, from: countryFrom(c.apiSlug, c.credits), pick: (): View => ({ kind: "country", slug: c.apiSlug, name: c.name, iso: c.iso }), mark: <CountryFlag iso={c.iso} /> }));
    const loading = appsView && allApps === null && !allFailed;
    const total = appsView ? allApps?.length ?? null : countries.length;
    return (
      <section className="bp" aria-label="Buy a number">
        <div className="bp-head">
          <BackButton onClick={() => go({ kind: "home" })} />
          <div>
            <h2 className="bp-title">{appsView ? "All apps" : "All countries"}</h2>
            <p className="bp-sub">
              {total === null ? "Pick an app" : `${digits(total)} ${appsView ? "apps and websites" : total === 1 ? "country" : "countries"}`}
            </p>
          </div>
        </div>
        <Search value={q} onChange={setQ} placeholder={appsView ? "Search an app" : "Search a country"} />
        {loading && <Skeleton />}
        {appsView && allFailed && (
          <p className="bp-note">
            Couldn&apos;t load the apps.{" "}
            <button
              type="button"
              className="link-btn"
              onClick={() => {
                setAllFailed(false);
                setAttempt((n) => n + 1);
              }}
            >
              Try again
            </button>
          </p>
        )}
        {!loading && !allFailed && items.length === 0 && <p className="bp-note">Nothing matches “{q.trim()}”.</p>}
        {items.length > 0 && (
          <ul className="bp-list">
            {items.map((r) => (
              <li key={r.key}>
                <button type="button" className="bp-row" onClick={() => go(r.pick())}>
                  {r.mark}
                  <span className="nm">{r.name}</span>
                  <PriceTag credits={r.from} from eq={eq} />
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>
    );
  }

  if (view.kind !== "home") {
    const list = (rows ?? []).filter((r) => match(r.name));
    return (
      <section className="bp" aria-label="Buy a number">
        <div className="bp-head">
          <BackButton onClick={() => go({ kind: "home" })} />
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
                  {r.inStock && eq && <small className="eq">{eq(credits)}</small>}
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
    .map((a) => ({ slug: a.apiSlug, name: a.name, from: appFrom(a.apiSlug, a.credits) }));
  for (const s of found) {
    if (!apps.some((a) => a.slug === s.slug)) apps.push({ slug: s.slug, name: s.name, from: s.from_credits });
  }
  const places = needle
    ? countries.filter((c) => match(c.name))
    : [...countries].sort((a, b) => b.stock - a.stock || a.name.localeCompare(b.name)).slice(0, TOP_COUNTRIES);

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
                  {a.from !== null && <PriceTag credits={a.from} from eq={eq} />}
                </button>
              </li>
            ))}
          </ul>
        )}
        {!needle && (
          <button type="button" className="bp-more" onClick={() => go({ kind: "all-apps" })}>
            View all apps
          </button>
        )}
      </div>
      <div className="bp-split" aria-hidden />
      <div className="bp-countries">
        <div className="bp-label">
          <span>{needle ? "Countries" : "Popular countries"}</span>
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
                  <PriceTag credits={countryFrom(c.apiSlug, c.credits)} from eq={eq} />
                </button>
              </li>
            ))}
          </ul>
        )}
        {!needle && countries.length > 0 && (
          <button type="button" className="bp-more" onClick={() => go({ kind: "all-countries" })}>
            View all {digits(countries.length)} {countries.length === 1 ? "country" : "countries"}
          </button>
        )}
      </div>
    </section>
  );
}

/** "from V 11", with "≈ ₦15" under it when the panel shows local prices. */
function PriceTag({ credits, from = false, eq }: { credits: number; from?: boolean; eq: Equivalent }) {
  return (
    <span className="bp-price">
      <span>
        {from && <span className="from">from</span>}
        <span className="pr num">{price(credits)}</span>
      </span>
      {eq && <small className="eq">{eq(credits)}</small>}
    </span>
  );
}

function BackButton({ onClick }: { onClick: () => void }) {
  return (
    <button type="button" className="bp-back" aria-label="Back" onClick={onClick}>
      <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden>
        <path d="M10 3L5 8l5 5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
    </button>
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
