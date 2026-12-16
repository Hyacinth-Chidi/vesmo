"use client";

import { useEffect, useState } from "react";
import { digits, getPacks, getPopular, type PackList, type Service } from "@/lib/api";
import { countryFromTimeZone, formatMinor, visitorTimeZone } from "@/lib/currency";
import AppLogo from "./AppLogo";
import VCoin from "./VCoin";

/** "Pay in your currency, spend vCredits": live packs in the visitor's currency
 *  (from the browser's time zone; [timeZone] is for tests) and popular apps;
 *  quiet when the API is down. */
export default function PricesSection({ timeZone }: { timeZone?: string }) {
  const [list, setList] = useState<PackList | null>(null);
  const [popular, setPopular] = useState<Service[] | null>(null);

  useEffect(() => {
    let live = true;
    getPacks(countryFromTimeZone(timeZone ?? visitorTimeZone())).then((p) => live && setList(p));
    getPopular().then((s) => live && setPopular(s));
    return () => {
      live = false;
    };
  }, [timeZone]);

  const apps = popular?.slice(0, 5) ?? [];
  const from = apps.length ? Math.min(...apps.map((s) => s.from_credits as number)) : null;

  return (
    <section id="prices" className="sec wrap">
      <div className="prices">
        <div>
          <h2>Pay in your currency, spend vCredits</h2>
          <p className="sub">Top up once through Korapay by card, bank transfer or mobile money, then use your vCredits on any app.</p>
          {from !== null && (
            <div className="rate">
              <span>Popular apps from</span>
              <VCoin size={30} />
              <span className="num" data-testid="from-price">{digits(from)}</span>
            </div>
          )}
          {apps.length > 0 && (
            <ul className="popular" aria-label="Popular apps">
              {apps.map((s) => (
                <li key={s.slug}>
                  <AppLogo slug={s.slug} name={s.name} size={32} />
                  <span className="x">{s.name}<small>{digits(s.country_count)} countries</small></span>
                  <span className="p"><VCoin />{digits(s.from_credits as number)}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
        {list?.currency && list.packs.length > 0 && (
          <ul className="packs" aria-label="vCredit packs">
            {list.packs.map((p) => (
              <li key={p.id} className="pk">
                <b><VCoin size={22} /><span className="num">{digits(p.credits)}</span>{p.badge && <span className="tag">{p.badge}</span>}</b>
                <span className="price">{formatMinor(p.price_minor, list.currency!)}</span>
              </li>
            ))}
            <li className="pk-note">Buy packs in the app&apos;s Wallet tab.</li>
          </ul>
        )}
      </div>
    </section>
  );
}
