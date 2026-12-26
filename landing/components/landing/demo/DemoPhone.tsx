import BrandPill from "@/components/BrandPill";
import { BrandTile, DEMO_APPS, type DemoApp } from "./brands";
import { Odometer } from "./Odometer";
import { ChipV, Coin, Countdown, CountdownAtRest, DemoFlag, DemoIcon, DemoToast } from "./parts";
import { deviceClass, phaseAt, reached } from "./timeline";

// Sample prices in vCredits, from the live catalog on 26 Dec 2026 ($0.05 a
// vCredit, 20% markup). The demo is a picture, so they don't change with it.
const POPULAR: readonly (readonly [DemoApp, string, number])[] = [
  ["whatsapp", "10 countries", 6],
  ["tiktok", "10 countries", 2],
  ["telegram", "8 countries", 6],
  ["google", "32 countries", 3],
];

/** WhatsApp's countries in the demo, cheapest first. The United Kingdom is the row the demo buys. */
export const DEMO_COUNTRIES: readonly (readonly [string, string, number])[] = [
  ["id", "Indonesia", 6],
  ["gb", "United Kingdom", 23],
  ["pt", "Portugal", 36],
  ["us", "United States", 44],
  ["mx", "Mexico", 48],
];

function AppTop() {
  return (
    <>
      <div className="lp-ph-greet">
        <span className="lp-ph-av">A</span>
        <span className="lp-ph-hi">
          <small>Good evening,</small>Ada
        </span>
        <span className="lp-ph-help">
          <DemoIcon name="chat" />
        </span>
      </div>
      <div className="lp-ph-bl">Your vCredits</div>
      <div className="lp-ph-bal">
        <Coin size={26} />
        <b>1,240</b>
        <span>vCredits</span>
      </div>
      <div className="lp-ph-acts">
        <span>
          <DemoIcon name="plus" />
          Top up
        </span>
        <span>
          <DemoIcon name="phone" />
          My numbers
        </span>
        <span>
          <DemoIcon name="lines" />
          History
        </span>
      </div>
      <div className="lp-ph-q">Who needs to text you?</div>
      <div className="lp-ph-search">
        <DemoIcon name="search" />
        <span>Search apps and websites</span>
      </div>
    </>
  );
}

/** The website's phone layout: its header, the empty number card and the buy panel's top. */
function WebTop() {
  return (
    <>
      <div className="lp-pw-head">
        <BrandPill small />
        <span className="lp-pw-bal">
          <Coin size={17} />
          <b className="num">1,240</b>
        </span>
        <span className="lp-ph-av">A</span>
      </div>
      <div className="lp-pw-card">
        <span className="lp-pw-chip">
          <ChipV />
        </span>
        <b>No active number</b>
        <small>Pick an app to get one</small>
      </div>
      <div className="lp-ph-q">Buy a number</div>
      <div className="lp-ph-search">
        <DemoIcon name="search" />
        <span>Search an app, website or country</span>
      </div>
      <div className="lp-pw-seg">
        <span className="lp-on">Apps</span>
        <span>Countries</span>
      </div>
    </>
  );
}

/**
 * The phone in the demo, drawn at moment `at` of the run (see timeline.ts):
 * the Android app, or with `web` the website in a phone's browser. It only
 * draws; CSS moves the screens from the classes the moment gives it.
 */
export function DemoPhone({ at, web = false }: { at: number; web?: boolean }) {
  const phase = phaseAt(at);
  const hasCode = reached(at, "code");
  return (
    <div className={`lp-pd${web ? " lp-pd-web" : ""} ${deviceClass(at)}`.trim()} data-phase={phase} aria-hidden="true">
      <div className="lp-pd-screen">
        <div className="lp-pd-status">
          <span>9:41</span>
          <span className="lp-pd-cam" />
          <span className="lp-pd-ic">
            <DemoIcon name="signal" />
            <DemoIcon name="wifi" />
            <DemoIcon name="batt" />
          </span>
        </div>
        {web && (
          <div className="lp-pd-url">
            <DemoIcon name="lock" />
            vesmo.techfamz.com
          </div>
        )}

        <div className="lp-ps lp-ps-home">
          {web ? <WebTop /> : <AppTop />}
          <div className="lp-ph-l">Popular</div>
          <div className="lp-ph-list">
            {POPULAR.map(([app, count, price]) => (
              <div key={app} className={app === "whatsapp" ? "lp-ph-row lp-t-app" : "lp-ph-row"}>
                <BrandTile app={app} size={30} />
                <span className="lp-nm">
                  {DEMO_APPS[app].name}
                  <small>{count}</small>
                </span>
                <span className="lp-pr">
                  <Coin size={15} />
                  <b>{price}</b>
                </span>
                {app === "whatsapp" && <span className="lp-tap" />}
              </div>
            ))}
          </div>
          <div className="lp-ph-tabs">
            <span className="lp-on">
              <DemoIcon name="home" />
              Services
            </span>
            <span>
              <DemoIcon name="phone" />
            </span>
            <span>
              <DemoIcon name="wallet" />
            </span>
            <span>
              <DemoIcon name="user" />
            </span>
          </div>
        </div>

        <div className="lp-ps lp-ps-ctry">
          <div className="lp-pc-head">
            <span className="lp-pc-back">
              <DemoIcon name="back" />
            </span>
            <BrandTile app="whatsapp" size={26} />
            <b>WhatsApp</b>
          </div>
          <div className="lp-pc-sub">Pick a country. Cheapest first.</div>
          {DEMO_COUNTRIES.map(([iso, name, price]) => (
            <div key={iso} className={iso === "gb" ? "lp-pc-row lp-t-uk" : "lp-pc-row"}>
              <DemoFlag iso={iso} size={22} />
              <span className="lp-nm">{name}</span>
              <span className="lp-pr">
                <Coin size={14} />
                <b>{price}</b>
              </span>
              {iso === "gb" && (
                <>
                  <span className="lp-tap" />
                  <span className="lp-pc-buy lp-t-buy">
                    Buy for V {price}
                    <span className="lp-tap" />
                  </span>
                </>
              )}
            </div>
          ))}
        </div>

        <div className="lp-ps lp-ps-num">
          <div className="lp-pn-head">
            <b>Your number</b>
            <DemoIcon name="close" />
          </div>
          <div className="lp-pn-card">
            <span className="lp-pn-brand">vesmo</span>
            <span className="lp-pn-chip">
              <i />
            </span>
            <span className="lp-pn-app">
              <BrandTile app="whatsapp" size={30} />
              <span className="lp-pn-flag">
                <DemoFlag iso="gb" size={13} ring={false} />
              </span>
            </span>
            <b className="lp-pn-no">+44 7700 900412</b>
            <span className="lp-pn-in">WhatsApp in UK</span>
            <b className="lp-ring" />
            <span className="lp-sheen" />
          </div>
          <div className="lp-pn-state">
            <div className="lp-pn-wait">
              <span>Waiting for the code</span>
              {reached(at, "number") ? <Countdown running={phase === "number"} /> : <CountdownAtRest />}
              <i className="lp-shim" />
            </div>
            <div className="lp-pn-code">
              <span>Code from WhatsApp</span>
              <span className="lp-code-digits lp-pn-digits">
                <Odometer value={hasCode ? "482 913" : "000 000"} roll={hasCode} />
              </span>
              <q>Your WhatsApp code: 482-913</q>
            </div>
          </div>
          <div className="lp-pn-acts">
            <span className="lp-pn-copy lp-t-copy">
              <i className="lp-a">Copy number</i>
              <i className="lp-b">Copy code</i>
              <span className="lp-tap" />
            </span>
            <span className="lp-pn-rep">
              <i className="lp-a">Cancel and refund</i>
              <i className="lp-b">Report a problem</i>
            </span>
          </div>
        </div>

        <DemoToast tile={24} />
      </div>
    </div>
  );
}
