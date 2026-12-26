"use client";

import { useLayoutEffect, useRef } from "react";
import BrandPill from "@/components/BrandPill";
import { BrandTile, DEMO_APPS, type DemoApp } from "./brands";
import { DEMO_COUNTRIES } from "./DemoPhone";
import { Odometer } from "./Odometer";
import { ChipV, Coin, Countdown, CountdownAtRest, DemoFlag, DemoIcon, DemoToast } from "./parts";
import { type Cursor, cursorAt, deviceClass, phaseAt, reached } from "./timeline";

/** Sample "from" prices, like DemoPhone's. */
const APPS: readonly (readonly [DemoApp, number])[] = [
  ["whatsapp", 6],
  ["telegram", 6],
  ["tiktok", 2],
  ["google", 3],
  ["instagram", 2],
];

/** Where the cursor points for each stop: an element, and how far across and down it. */
const AIM: Record<Cursor, readonly [string, number, number]> = {
  rest: [".lp-bw-earlier", 0.86, 0.8],
  app: [".lp-w-app", 0.3, 0.5],
  row: [".lp-w-uk", 0.38, 0.55],
  buy: [".lp-w-uk .lp-bw-buy", 0.5, 0.6],
  copy: [".lp-w-copy", 0.5, 0.6],
};

function offsetIn(el: HTMLElement, root: HTMLElement) {
  let x = 0;
  let y = 0;
  let n: HTMLElement | null = el;
  while (n && n !== root) {
    x += n.offsetLeft;
    y += n.offsetTop;
    n = n.offsetParent as HTMLElement | null;
  }
  return { x, y };
}

/**
 * The website in a desktop browser window (860 × 540), drawn at moment `at`
 * of the run. A cursor glides to what the visitor would click; CSS moves the
 * rest from the classes the moment gives it.
 */
export function DemoBrowser({ at }: { at: number }) {
  const page = useRef<HTMLDivElement>(null);
  const pointer = useRef<HTMLSpanElement>(null);
  const phase = phaseAt(at);
  const cursor = cursorAt(at);
  const hasCode = reached(at, "code");

  useLayoutEffect(() => {
    const root = page.current;
    const arrow = pointer.current;
    const [selector, fx, fy] = AIM[cursor];
    const target = root?.querySelector<HTMLElement>(selector);
    if (!root || !arrow || !target) return;
    const p = offsetIn(target, root);
    arrow.style.transform = `translate(${p.x + target.offsetWidth * fx - 4}px, ${p.y + target.offsetHeight * fy - 3}px)`;
  }, [cursor]);

  return (
    <div className={`lp-bd ${deviceClass(at)}`.trim()} data-phase={phase} aria-hidden="true">
      <div className="lp-bd-bar">
        <span className="lp-bd-dots">
          <i />
          <i />
          <i />
        </span>
        <span className="lp-bd-url">
          <DemoIcon name="lock" />
          vesmo.techfamz.com
        </span>
        <span className="lp-bd-sp" />
      </div>
      <div className="lp-bd-page" ref={page}>
        <div className="lp-bw-top">
          <BrandPill small />
          <span className="lp-bw-bal">
            <Coin size={20} />
            <b className="num">1,240</b>
            <span className="lp-bw-tu">Top up</span>
          </span>
          <span className="lp-bw-av">A</span>
        </div>
        <div className="lp-bw-grid">
          <div className="lp-bw-panel">
            <div className="lp-bwp lp-bwp-home">
              <div className="lp-bw-title">Buy a number</div>
              <div className="lp-bw-search">
                <DemoIcon name="search" />
                Search an app, website or country
              </div>
              <div className="lp-bw-label">
                <span>Popular apps</span>
                <span>Prices in vCredits</span>
              </div>
              {APPS.map(([app, price]) => (
                <div key={app} className={app === "whatsapp" ? "lp-bw-row lp-w-app" : "lp-bw-row"}>
                  <BrandTile app={app} size={26} />
                  <span className="lp-nm">{DEMO_APPS[app].name}</span>
                  <span className="lp-fr">from</span>
                  <b className="lp-pr num">V {price}</b>
                </div>
              ))}
              <div className="lp-bw-more">View all apps</div>
            </div>
            <div className="lp-bwp lp-bwp-ctry">
              <div className="lp-bw-chead">
                <span className="lp-bw-back">
                  <DemoIcon name="back" />
                </span>
                <BrandTile app="whatsapp" size={24} />
                <b>WhatsApp</b>
              </div>
              <div className="lp-bw-label">
                <span>Countries, cheapest first</span>
                <span>Price</span>
              </div>
              {DEMO_COUNTRIES.map(([iso, name, price]) => (
                <div key={iso} className={iso === "gb" ? "lp-bw-row lp-w-uk" : "lp-bw-row"}>
                  <DemoFlag iso={iso} size={20} />
                  <span className="lp-nm">{name}</span>
                  <b className="lp-pr num">V {price}</b>
                  {iso === "gb" && <span className="lp-bw-buy">Buy for V {price}</span>}
                </div>
              ))}
            </div>
          </div>

          <div className="lp-bw-main">
            <div className="lp-bw-h">Your numbers</div>
            <div className="lp-bw-active">
              <div className="lp-wcard">
                <div className="lp-wc-chip">
                  <ChipV />
                </div>
                <div className="lp-wc lp-wc-empty">
                  <b>No active number</b>
                  <span>Pick an app to get one</span>
                  <em>
                    <span>Your code shows up here</span>
                  </em>
                </div>
                <div className="lp-wc lp-wc-wait">
                  <b className="lp-wc-no">+44 7700 900412</b>
                  <span>
                    WhatsApp <DemoFlag iso="gb" size={14} ring={false} /> United Kingdom
                  </span>
                  <em>
                    <span>Waiting for the code</span>
                    {reached(at, "number") ? <Countdown running={phase === "number"} /> : <CountdownAtRest />}
                  </em>
                </div>
                <div className="lp-wc lp-wc-code">
                  <small>Code arrived</small>
                  <span className="lp-code-digits lp-wc-digits">
                    <Odometer value={hasCode ? "482 913" : "000 000"} roll={hasCode} />
                  </span>
                  <em>
                    <span>WhatsApp, +44 7700 900412</span>
                  </em>
                </div>
                <b className="lp-ring" />
                <span className="lp-sheen" />
              </div>
              <div className="lp-bw-side">
                <div className="lp-sd lp-sd-empty">
                  <p>Pick an app on the left. Your number shows up here, and so does the code.</p>
                </div>
                <div className="lp-sd lp-sd-wait">
                  <p>Use this number in WhatsApp. The code appears here the moment it arrives.</p>
                  <div className="lp-sd-btns">
                    <span className="lp-b-w">Copy number</span>
                    <span className="lp-b-g">Cancel and refund</span>
                  </div>
                </div>
                <div className="lp-sd lp-sd-code">
                  <p>Your WhatsApp code arrived. Copy it into WhatsApp to finish signing up.</p>
                  <div className="lp-sd-btns">
                    <span className="lp-b-w lp-w-copy">Copy code</span>
                    <span className="lp-b-g">Report a problem</span>
                  </div>
                </div>
              </div>
            </div>
            <div className="lp-bw-earlier">
              <div className="lp-bw-el">Earlier numbers</div>
              <div className="lp-bw-er">
                <BrandTile app="telegram" size={26} />
                <span className="lp-nm">
                  Telegram<small>+1 202 555 0143, United States</small>
                </span>
                <b className="num lp-ec">55 210</b>
                <span className="lp-tag">Done</span>
              </div>
              <div className="lp-bw-er">
                <BrandTile app="google" size={26} />
                <span className="lp-nm">
                  Google<small>+63 917 555 0148, Philippines</small>
                </span>
                <span className="lp-nc">No code</span>
                <span className="lp-tag">Refunded</span>
              </div>
            </div>
          </div>
        </div>

        <DemoToast tile={22} />
        <span className="lp-cursor" ref={pointer}>
          <DemoIcon name="cursor" />
          <i />
        </span>
      </div>
    </div>
  );
}
