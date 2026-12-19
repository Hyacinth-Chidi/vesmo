import type { CSSProperties } from "react";
import PlayButton from "@/components/PlayButton";
import { homeFigures, homeLead, type Totals } from "./copy";
import { HeroArt } from "./HeroArt";
import { RollingCode } from "./RollingCode";

/** The page's one on-load moment: each part rises in 90 ms after the one before. */
const rise = (i: number) => ({ "--i": i }) as CSSProperties;

/**
 * The homepage hero, one H1 for every screen. Computers: the text beside the
 * app running in a phone, with silver objects around it. Phones: the giant
 * rolling code under the H1, then the lead and a full-width button.
 */
export function Hero({ totals }: { totals: Totals }) {
  return (
    <section className="lp-hero wrap" aria-labelledby="lp-hero-title">
      <div className="lp-hero-text">
        <h1 id="lp-hero-title" className="lp-rise" style={rise(0)}>
          Virtual numbers for SMS verification
        </h1>
        <div className="lp-hero-code phone-only lp-rise" style={rise(1)}>
          <RollingCode />
        </div>
        <p className="lp-lead lp-rise" style={rise(1)}>
          {homeLead(totals)}
        </p>
        <div className="lp-hero-cta lp-rise" style={rise(2)}>
          <a href="#buy" className="pill">
            Get a number
          </a>
          <div className="desk-only">
            <PlayButton />
          </div>
        </div>
        <ul className="lp-facts desk-only lp-rise" style={rise(3)} aria-label="Vesmo at a glance">
          {homeFigures(totals).map((f) => (
            <li key={f.label}>
              <b className="num">{f.value}</b>
              <span>{f.label}</span>
            </li>
          ))}
          <li>No code, no charge</li>
        </ul>
        <p className="lp-note phone-only lp-rise" style={rise(3)}>
          No code, no charge. Refunds are automatic.
        </p>
      </div>
      <div className="lp-hero-art desk-only lp-rise" style={rise(2)}>
        <HeroArt />
      </div>
    </section>
  );
}
