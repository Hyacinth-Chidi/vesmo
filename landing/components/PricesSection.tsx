"use client";

import { useEffect, useState } from "react";
import { digits, getPacks, getPopular, naira, type Pack, type Service } from "@/lib/api";
import AppLogo from "./AppLogo";
import VCoin from "./VCoin";

/** "Pay in naira, spend vCredits": live packs and popular apps; quiet when the API is down. */
export default function PricesSection() {
  const [packs, setPacks] = useState<Pack[] | null>(null);
  const [popular, setPopular] = useState<Service[] | null>(null);

  useEffect(() => {
    let live = true;
    getPacks().then((p) => live && setPacks(p));
    getPopular().then((s) => live && setPopular(s));
    return () => {
      live = false;
    };
  }, []);

  const apps = popular?.slice(0, 5) ?? [];
  const from = apps.length ? Math.min(...apps.map((s) => s.from_credits as number)) : null;

  return (
    <section id="prices" className="sec wrap">
      <div className="prices">
        <div>
          <h2>Pay in naira, spend vCredits</h2>
          <p className="sub">Top up once with your card or a bank transfer through Korapay, then use your vCredits on any app.</p>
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
        {packs && packs.length > 0 && (
          <ul className="packs" aria-label="vCredit packs">
            {packs.map((p) => (
              <li key={p.id} className="pk">
                <b><VCoin size={22} /><span className="num">{digits(p.credits)}</span>{p.badge && <span className="tag">{p.badge}</span>}</b>
                <span className="naira">{naira(p.korapay_kobo)}</span>
              </li>
            ))}
            <li className="pk-note">Buy packs in the app&apos;s Wallet tab.</li>
          </ul>
        )}
      </div>
    </section>
  );
}
