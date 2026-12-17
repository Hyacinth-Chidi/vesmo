import { site } from "@/lib/site";
import { LandingIcon } from "./icons";

/** One quiet row of facts: who takes the payment, refunds, local prices, support. */
export function TrustStrip() {
  return (
    <section className="lt" aria-label="Payments and support">
      <ul className="lt-list">
        <li>
          <span className="l-ic sm"><LandingIcon name="lock" size={18} /></span>Payments by Korapay
        </li>
        <li>
          <span className="l-ic sm"><LandingIcon name="refund" size={18} /></span>No code, no charge
        </li>
        <li>
          <span className="l-ic sm"><LandingIcon name="card" size={18} /></span>Prices in your currency
        </li>
        <li>
          <span className="l-ic sm"><LandingIcon name="mail" size={18} /></span>
          <a href={`mailto:${site.supportEmail}`}>Support: {site.supportEmail}</a>
        </li>
      </ul>
    </section>
  );
}

export default TrustStrip;
