"use client";

import { useEffect, useState } from "react";
import { SheetButton } from "@/components/SheetButton";
import VCoin from "@/components/VCoin";
import { digits, getPacks, type PackList } from "@/lib/api";
import { countryFromTimeZone, formatMinor, visitorTimeZone } from "@/lib/currency";

function currencyName(code: string): string {
  try {
    return new Intl.DisplayNames(["en"], { type: "currency" }).of(code) ?? code;
  } catch {
    return code;
  }
}

/**
 * "Top up once, spend on any app": the live packs in the visitor's currency
 * (from the browser's time zone; `timeZone` is for tests), each with how many
 * numbers of a popular app it buys. Quiet when the API is down.
 */
export function PacksSection({ perApp, timeZone }: { perApp: { name: string; from: number } | null; timeZone?: string }) {
  const [list, setList] = useState<PackList | null>(null);

  useEffect(() => {
    let live = true;
    void getPacks(countryFromTimeZone(timeZone ?? visitorTimeZone())).then((p) => live && setList(p));
    return () => {
      live = false;
    };
  }, [timeZone]);

  const currency = list?.currency ?? null;
  return (
    <section id="prices" className="sec hp" aria-labelledby="hp-title">
      <div className="hp-head">
        <h2 id="hp-title">Top up once, spend on any app</h2>
        {currency && list && list.packs.length > 0 && <span className="hp-cur">Prices in {currencyName(currency.code)}</span>}
      </div>
      {currency && list && list.packs.length > 0 && (
        <ul className="hp-packs" aria-label="vCredit packs">
          {list.packs.map((p) => {
            const n = perApp && perApp.from > 0 ? Math.floor(p.credits / perApp.from) : 0;
            return (
              <li key={p.id} className={p.badge ? "hp-pack on" : "hp-pack"}>
                {p.badge && <span className="hp-badge">{p.badge}</span>}
                <span className="hp-v">
                  <VCoin size={20} />
                  <span className="num">{digits(p.credits)}</span>
                </span>
                <span className="hp-price num">{formatMinor(p.price_minor, currency)}</span>
                {perApp && n > 0 && (
                  <span className="hp-about">
                    About {digits(n)} {perApp.name} numbers
                  </span>
                )}
              </li>
            );
          })}
        </ul>
      )}
      <div className="hp-foot">
        <SheetButton sheet="create-account" next="/wallet/" className="pill">
          Create account to top up
        </SheetButton>
        <p>Pay by card, bank transfer or mobile money through Korapay. vCredits don&apos;t expire while your account is open.</p>
      </div>
    </section>
  );
}

export default PacksSection;
