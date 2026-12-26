import Link from "next/link";
import type { ReactNode } from "react";
import AppLogo from "@/components/AppLogo";
import CountryFlag from "@/components/CountryFlag";
import SiteFooter, { footerPopular } from "@/components/SiteFooter";
import { SiteHeader } from "@/components/SiteHeader";
import { BuyPanel } from "@/components/shop/BuyPanel";
import { LivePrice } from "@/components/LivePrice";
import type { AppPage, CountryPage, FrameBuild } from "@/lib/catalog";
import { faqLd } from "@/lib/seo";
import { Breadcrumbs } from "./Breadcrumbs";
import { JsonLd } from "./JsonLd";

export type Faq = { q: string; a: string }[];
export type Figure = { value: ReactNode; label: ReactNode };

/**
 * The frame of an app or country page: the landing header, the buy panel on
 * the left (desktop), the page's own content on the right, and the footer.
 */
export function SeoPage(p: {
  build: FrameBuild;
  open: { app?: string; country?: string; name: string };
  crumbs: { name: string; path: string }[];
  children: ReactNode;
}) {
  return (
    <>
      <SiteHeader variant="landing" />
      <main className="vp wrap">
        <aside className="vp-buy desk-only" aria-label="Buy">
          <div className="hs-panel">
            <BuyPanel popular={p.build.popular} countries={p.build.countries} open={p.open} />
          </div>
        </aside>
        <div className="vp-main">
          <Breadcrumbs items={p.crumbs} />
          {p.children}
        </div>
      </main>
      <SiteFooter popular={footerPopular(p.build)} />
    </>
  );
}

/** The page's headline, its lead sentences and three figures. */
export function SeoHero({ logo, h1, lead, figures, label }: { logo: ReactNode; h1: string; lead: ReactNode[]; figures: Figure[]; label: string }) {
  return (
    <header className="vp-hero">
      <div className="vp-logo">{logo}</div>
      <h1>{h1}</h1>
      {lead.map((l, i) => (
        <p key={i} className="vp-lead">
          {l}
        </p>
      ))}
      <ul className="hh-figs vp-figs" aria-label={label}>
        {figures.map((f, i) => (
          <li key={i}>
            <b className="num">{f.value}</b>
            <span>{f.label}</span>
          </li>
        ))}
      </ul>
    </header>
  );
}

/** Questions as expandable items, with their FAQPage structured data. */
export function SeoFaq({ title, faq }: { title: string; faq: Faq }) {
  return (
    <section className="sec hq vp-sec" aria-labelledby="vp-faq">
      <h2 id="vp-faq">{title}</h2>
      <div className="faq">
        {faq.map((f) => (
          <details key={f.q}>
            <summary>{f.q}</summary>
            <p>{f.a}</p>
          </details>
        ))}
      </div>
      <JsonLd data={faqLd(faq)} />
    </section>
  );
}

/** "Also popular": links to other app or country pages. */
export function AlsoPopular({ pages }: { pages: (AppPage | CountryPage)[] }) {
  if (pages.length === 0) return null;
  return (
    <nav className="sec hl vp-sec" aria-labelledby="vp-also">
      <h2 id="vp-also">Also popular</h2>
      <ul className="hl-list vp-also">
        {pages.map((p) => (
          <li key={p.slug}>
            <Link href={`/virtual-number/${p.slug}/`} className="hl-link">
              {p.kind === "app" ? <AppLogo slug={p.apiSlug} name={p.name} size={30} /> : <CountryFlag iso={p.iso} size={26} />}
              <span className="nm">
                {p.name} virtual number
                <small>
                  from {p.kind === "app" ? <LivePrice app={p.apiSlug} initial={p.from} /> : <LivePrice country={p.apiSlug} initial={p.from} />}
                </small>
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}

/** How many links "Also popular" shows. */
export const ALSO = 6;
