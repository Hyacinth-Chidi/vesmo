"use client";

import { type CSSProperties, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { SheetButton } from "@/components/SheetButton";
import { digits, getPacks, type PackList } from "@/lib/api";
import { countryFromTimeZone, currencyName, formatMinor, visitorTimeZone } from "@/lib/currency";
import { useLivePrices } from "@/lib/livePrices";

/** How many coins a pack's stack has, by its rank from the smallest pack: 2, 4, 6, then 9 for every bigger one. */
export function coinCount(rank: number): number {
  return [2, 4, 6, 9][Math.min(rank, 3)];
}

const noSubscribe = () => () => {};
const canObserve = () => typeof IntersectionObserver !== "undefined";

/** A pack's stack of silver coins, seen at an angle; the top coin shows a V. */
function Stack({ n, badge }: { n: number; badge?: string }) {
  return (
    <div className="lp-stk" style={{ "--n": n } as CSSProperties}>
      {badge && <span className="lp-badge">{badge}</span>}
      {Array.from({ length: n }, (_, k) => (
        <i key={k} aria-hidden="true" style={{ "--k": k } as CSSProperties} />
      ))}
    </div>
  );
}

/**
 * "Top up once, spend on any app": the live packs in the visitor's currency
 * (from the browser's time zone; `timeZone` is for tests), each a stack of
 * silver coins that grows with the pack, with how many numbers of a popular
 * app it buys. The coins drop in once, the first time the section is on
 * screen. Skeleton stacks while the packs load; quiet when the API is down.
 */
/** `perApp`: the app the packs are counted in ("About 20 WhatsApp numbers"), with its API slug and the build's price. */
export function PacksSection({ perApp, timeZone }: { perApp: { slug?: string; name: string; from: number } | null; timeZone?: string }) {
  const live = useLivePrices(Boolean(perApp?.slug));
  /** undefined while loading, null when the API is down. */
  const [list, setList] = useState<PackList | null | undefined>(undefined);
  const section = useRef<HTMLElement>(null);
  const [inView, setInView] = useState(false);
  const observable = useSyncExternalStore(noSubscribe, canObserve, () => true);

  useEffect(() => {
    let live = true;
    void getPacks(countryFromTimeZone(timeZone ?? visitorTimeZone())).then((p) => live && setList(p));
    return () => {
      live = false;
    };
  }, [timeZone]);

  useEffect(() => {
    const el = section.current;
    if (!el || typeof IntersectionObserver === "undefined") return;
    const io = new IntersectionObserver(
      (entries) => {
        if (!entries.some((e) => e.isIntersecting)) return;
        setInView(true);
        io.disconnect();
      },
      { threshold: 0.2 },
    );
    io.observe(el);
    return () => io.disconnect();
  }, []);

  const seen = inView || !observable;
  const currency = list?.currency ?? null;
  const packs = currency && list ? list.packs : [];
  const rank = new Map([...packs].sort((a, b) => a.credits - b.credits).map((p, i) => [p.id, i]));

  return (
    <section
      ref={section}
      id="prices"
      className={seen ? "lp-prices lp-sec wrap lp-seen" : "lp-prices lp-sec wrap"}
      aria-labelledby="lp-prices-title"
      aria-busy={list === undefined}
    >
      <div className="lp-pr-head">
        <h2 id="lp-prices-title" className="lp-h2">
          Top up once, spend on any app
        </h2>
        {currency && packs.length > 0 && <span className="lp-pr-cur">Prices in {currencyName(currency.code)}</span>}
      </div>
      {list === undefined && (
        <ul className="lp-packs" aria-hidden="true">
          {[0, 1, 2].map((i) => (
            <li key={i} className="lp-pack lp-sk">
              <Stack n={coinCount(i)} />
              <span className="lp-skl lp-skl-v" />
              <span className="lp-skl" />
            </li>
          ))}
        </ul>
      )}
      {currency && packs.length > 0 && (
        <ul className="lp-packs" aria-label="vCredit packs">
          {packs.map((p, i) => {
            const per = perApp ? ((perApp.slug ? live?.app(perApp.slug) : undefined) ?? perApp.from) : 0;
            const n = per > 0 ? Math.floor(p.credits / per) : 0;
            return (
              <li key={p.id} className={p.badge ? "lp-pack lp-best" : "lp-pack"} style={{ "--pd": `${i * 150}ms` } as CSSProperties}>
                <Stack n={coinCount(rank.get(p.id) ?? 0)} badge={p.badge || undefined} />
                <b className="lp-pv num">{digits(p.credits)}</b>
                <span className="lp-pl">vCredits</span>
                <span className="lp-pp num">{formatMinor(p.price_minor, currency)}</span>
                {perApp && n > 0 && (
                  <span className="lp-pa">
                    About {digits(n)} {perApp.name} numbers
                  </span>
                )}
              </li>
            );
          })}
        </ul>
      )}
      <div className="lp-pr-foot">
        <SheetButton sheet="create-account" next="/wallet/" className="pill">
          Create account to top up
        </SheetButton>
        <p>Pay by card, bank transfer or mobile money through Korapay. vCredits don&apos;t expire while your account is open.</p>
      </div>
    </section>
  );
}

export default PacksSection;
