import type { Metadata } from "next";
import "./home.css";
import SiteFooter, { footerPopular } from "@/components/SiteFooter";
import { SiteHeader } from "@/components/SiteHeader";
import { AndroidApp } from "@/components/landing/AndroidApp";
import { ClosingCta } from "@/components/landing/ClosingCta";
import { Faq } from "@/components/landing/Faq";
import { Hero } from "@/components/landing/Hero";
import { HomeShell } from "@/components/landing/HomeShell";
import { PacksSection } from "@/components/landing/PacksSection";
import { Stage } from "@/components/landing/Stage";
import { TrustStrip } from "@/components/landing/TrustStrip";
import { UseCases } from "@/components/landing/UseCases";
import { WhyVesmo } from "@/components/landing/WhyVesmo";
import { AppLinks, CountryLinks } from "@/components/landing/PhoneLanding";
import { JsonLd } from "@/components/seo/JsonLd";
import { BuyPanel } from "@/components/shop/BuyPanel";
import { frameBuildFrom, siteIndex, topApps } from "@/lib/catalog";
import { organizationLd } from "@/lib/seo";

export const metadata: Metadata = {
  title: { absolute: "Virtual numbers for SMS verification | Vesmo" },
  description:
    "Receive SMS online with a virtual phone number. Verify WhatsApp, Telegram, Google and other apps, pay in your own currency, and get your vCredits back if no code comes.",
  alternates: { canonical: "/" },
};

/** How many app and country links the landing page lists. */
const APP_LINKS = 12;
const COUNTRY_LINKS = 12;

export default async function Home() {
  const index = await siteIndex();
  const build = frameBuildFrom(index);
  const whatsapp = index.apps.find((a) => a.apiSlug === "whatsapp") ?? index.apps[0];
  const topCountries = [...index.countries].sort((a, b) => b.stock - a.stock || a.name.localeCompare(b.name)).slice(0, COUNTRY_LINKS);

  return (
    <HomeShell build={build}>
      <SiteHeader variant="landing" />
      <main className="lp">
        <Hero totals={index.totals} />
        <Stage />
        <section id="buy" className="lp-buy wrap" aria-labelledby="lp-buy-title">
          <h2 id="lp-buy-title" className="lp-h2">
            Get a virtual number for any app
          </h2>
          <p className="lp-sub">Search the app you need to verify, then pick a country.</p>
          <div className="lp-buy-panel">
            <BuyPanel popular={build.popular} countries={build.countries} localPrices />
          </div>
        </section>
        <WhyVesmo totals={index.totals} />
        <UseCases />
        {/* The sections below get their own wrap as they are redone (Tasks 8 and 9). */}
        <div className="wrap">
          <AppLinks apps={topApps(index.apps, APP_LINKS)} />
          <CountryLinks countries={topCountries} />
          <PacksSection perApp={whatsapp ? { name: whatsapp.name, from: whatsapp.from } : null} />
          <TrustStrip />
          <AndroidApp />
          <Faq />
          <ClosingCta />
        </div>
        <JsonLd data={organizationLd()} />
      </main>
      <SiteFooter popular={footerPopular(build)} />
    </HomeShell>
  );
}
