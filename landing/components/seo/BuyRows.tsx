"use client";

import { useState } from "react";
import AppLogo from "@/components/AppLogo";
import CountryFlag from "@/components/CountryFlag";
import { useBuy } from "@/components/shop/useBuy";
import { digits } from "@/lib/api";
import { useLivePrices } from "@/lib/livePrices";

export type BuyRow = { key: string; service: string; country: string; name: string; credits: number } & (
  | { flag: string }
  | { logo: string }
);

/**
 * Price rows with a Buy pill each: the build's prices, then today's once the
 * server answers. The server checks the price when someone buys, so a stale
 * price shows the new one instead of charging it. Long lists show `limit` rows
 * and a button for the rest.
 */
export function BuyRows({ rows, limit, more }: { rows: BuyRow[]; limit?: number; more?: string }) {
  const [all, setAll] = useState(false);
  const [prices, setPrices] = useState<Record<string, number>>({});
  const { buy, busy } = useBuy((b) => setPrices((p) => ({ ...p, [`${b.service}/${b.country}`]: b.credits })));
  const live = useLivePrices();
  const shown = all || !limit ? rows : rows.slice(0, limit);

  return (
    <>
      <ul className="bp-list vp-rows">
        {shown.map((r) => {
          const credits = prices[`${r.service}/${r.country}`] ?? live?.listing(r.service, r.country) ?? r.credits;
          return (
            <li key={r.key} className="bp-row">
              {"flag" in r ? <CountryFlag iso={r.flag} /> : <AppLogo slug={r.logo} name={r.name} size={28} />}
              <span className="nm">{r.name}</span>
              <button
                type="button"
                className="bp-buy num"
                disabled={busy}
                onClick={() => void buy({ service: r.service, country: r.country, credits })}
              >
                Buy for V {digits(credits)}
              </button>
            </li>
          );
        })}
      </ul>
      {!all && limit !== undefined && rows.length > limit && (
        <button type="button" className="vp-more" onClick={() => setAll(true)}>
          {more ?? `See all ${digits(rows.length)}`}
        </button>
      )}
    </>
  );
}

export default BuyRows;
