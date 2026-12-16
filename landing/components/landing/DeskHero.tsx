import AppLogo from "@/components/AppLogo";
import { SheetButton } from "@/components/SheetButton";
import PlayButton from "@/components/PlayButton";
import { SimCard } from "@/components/SimCard";
import { site } from "@/lib/site";
import { homeFigures, homeLead, type Totals } from "./copy";

/**
 * The homepage hero. One H1 for every screen size: on desktop the headline
 * sits beside the big tilted SIM card at the moment a code arrives; on phones
 * the card stands straight with a floating "SMS received" notification.
 */
export function DeskHero({ totals }: { totals: Totals }) {
  return (
    <section className="hh" aria-labelledby="hh-title">
      <div className="hh-text">
        <h1 id="hh-title">Virtual numbers for SMS verification</h1>
        <p className="hh-lead">{homeLead(totals)}</p>
        <div className="hh-cta desk-only">
          <SheetButton sheet="create-account" className="pill">
            Create account
          </SheetButton>
          {site.playUrl && <PlayButton />}
        </div>
        <div className="hh-phonecard phone-only" aria-hidden>
          <SimCard phone="+44 7700 900412" service="Telegram" country={{ name: "United Kingdom", iso: "gb" }} status="Virtual number" />
          <div className="hh-note">
            <AppLogo slug="telegram" name="Telegram" size={32} />
            <span>
              <small>SMS received, now</small>
              Telegram code: <b className="num">482 913</b>
            </span>
          </div>
        </div>
        <div className="hh-get">
          <a href="#buy" className="pill phone-only">
            Get a virtual number
          </a>
          <p>No code, no charge. Refunds are automatic.</p>
        </div>
        <ul className="hh-figs" aria-label="Vesmo in numbers">
          {homeFigures(totals).map((f) => (
            <li key={f.label}>
              <b className="num">{f.value}</b>
              <span>{f.label}</span>
            </li>
          ))}
        </ul>
      </div>
      <div className="hh-card desk-only" aria-hidden>
        <SimCard tilt phone="+44 7700 900412" service="Telegram" code="482913" caption="Code arrived" />
      </div>
    </section>
  );
}

export default DeskHero;
