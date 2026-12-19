import { SheetButton } from "@/components/SheetButton";
import VesmoMark from "@/components/VesmoMark";
import { site } from "@/lib/site";
import { LandingIcon } from "./icons";

/**
 * The last word before the footer: the big silver mark, one clear next step,
 * and the facts people check before they pay.
 */
export function ClosingCta() {
  return (
    <section className="lp-close wrap" aria-labelledby="lp-close-title">
      <div className="lp-close-glow" aria-hidden="true" />
      <div className="lp-close-mark" aria-hidden="true">
        <VesmoMark size={190} />
      </div>
      <h2 id="lp-close-title" className="lp-h2">
        Get your first virtual number
      </h2>
      <div className="lp-close-cta">
        <SheetButton sheet="create-account" className="pill">
          Create account
        </SheetButton>
        <a href="#prices" className="pill ghost">
          See prices
        </a>
      </div>
      <ul className="lp-trust" aria-label="Payments and support">
        <li>
          <span className="lp-trust-ic">
            <LandingIcon name="lock" size={16} />
          </span>
          Payments by Korapay
        </li>
        <li>
          <span className="lp-trust-ic">
            <LandingIcon name="refund" size={16} />
          </span>
          No code, no charge
        </li>
        <li>
          <span className="lp-trust-ic">
            <LandingIcon name="card" size={16} />
          </span>
          Prices in your currency
        </li>
        <li>
          <span className="lp-trust-ic">
            <LandingIcon name="mail" size={16} />
          </span>
          <a href={`mailto:${site.supportEmail}`}>{site.supportEmail}</a>
        </li>
      </ul>
    </section>
  );
}

export default ClosingCta;
