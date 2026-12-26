import Link from "next/link";
import AppLogo from "@/components/AppLogo";
import CountryFlag from "@/components/CountryFlag";
import { LivePrice } from "@/components/LivePrice";
import { digits } from "@/lib/api";
import type { AppPage, CountryPage } from "@/lib/catalog";

/** The row's arrow: it slides 3px right when the row is hovered. */
function Chevron() {
  return (
    <span className="lp-ln-chev" aria-hidden="true">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
        <path d="m9 6 6 6-6 6" />
      </svg>
    </span>
  );
}

/** "Virtual numbers for popular apps": links to each app's page, with "from" prices that update to today's. */
export function AppLinks({ apps }: { apps: AppPage[] }) {
  return (
    <section className="lp-ln-sec" aria-labelledby="lp-apps-title">
      <h2 id="lp-apps-title" className="lp-h2">
        Virtual numbers for popular apps
      </h2>
      <ul className="lp-ln-list">
        {apps.map((a) => (
          <li key={a.slug}>
            <Link href={`/virtual-number/${a.slug}/`} className="lp-ln">
              <AppLogo slug={a.apiSlug} name={a.name} size={40} />
              <span className="lp-ln-nm">
                {a.name} virtual number
                <small>
                  from <LivePrice app={a.apiSlug} initial={a.from} /> in {digits(a.countries.length)} {a.countries.length === 1 ? "country" : "countries"}
                </small>
              </span>
              <Chevron />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** "Virtual phone numbers by country": links to each country's page, each flag in a silver ring. */
export function CountryLinks({ countries }: { countries: CountryPage[] }) {
  return (
    <section className="lp-ln-sec" aria-labelledby="lp-countries-title">
      <h2 id="lp-countries-title" className="lp-h2">
        Virtual phone numbers by country
      </h2>
      <ul className="lp-ln-list">
        {countries.map((c) => (
          <li key={c.slug}>
            <Link href={`/virtual-number/${c.slug}/`} className="lp-ln">
              <span className="lp-fcoin lp-ln-flag">
                <CountryFlag iso={c.iso} size={34} />
              </span>
              <span className="lp-ln-nm">
                {c.name} number
                <small>
                  from <LivePrice country={c.apiSlug} initial={c.from} />
                </small>
              </span>
              <Chevron />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
