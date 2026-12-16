import Link from "next/link";
import AppLogo from "@/components/AppLogo";
import CountryFlag from "@/components/CountryFlag";
import { digits } from "@/lib/api";
import type { AppPage, CountryPage } from "@/lib/catalog";

/** "Virtual numbers for popular apps": links to each app's page, with live "from" prices as of the build. */
export function AppLinks({ apps }: { apps: AppPage[] }) {
  return (
    <section className="sec hl hl-a" aria-labelledby="hl-apps">
      <h2 id="hl-apps">Virtual numbers for popular apps</h2>
      <ul className="hl-list">
        {apps.map((a) => (
          <li key={a.slug}>
            <Link href={`/virtual-number/${a.slug}/`} className="hl-link">
              <AppLogo slug={a.apiSlug} name={a.name} size={32} />
              <span className="nm">
                {a.name} virtual number
                <small>
                  from V {digits(a.from)} in {digits(a.countries.length)} {a.countries.length === 1 ? "country" : "countries"}
                </small>
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** "Virtual phone numbers by country": links to each country's page. */
export function CountryLinks({ countries }: { countries: CountryPage[] }) {
  return (
    <section className="sec hl hl-c" aria-labelledby="hl-countries">
      <h2 id="hl-countries">Virtual phone numbers by country</h2>
      <ul className="hl-list">
        {countries.map((c) => (
          <li key={c.slug}>
            <Link href={`/virtual-number/${c.slug}/`} className="hl-link">
              <CountryFlag iso={c.iso} size={28} />
              <span className="nm">
                {c.name} number
                <small>from V {digits(c.from)}</small>
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
