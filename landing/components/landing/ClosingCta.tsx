import { SheetButton } from "@/components/SheetButton";

/** The last word before the footer: one clear next step. */
export function ClosingCta() {
  return (
    <section className="lc" aria-labelledby="lc-title">
      <h2 id="lc-title">Get your first virtual number</h2>
      <div className="lc-actions">
        <SheetButton sheet="create-account" className="pill">
          Create account
        </SheetButton>
        <a href="#prices" className="ghost">
          See prices
        </a>
      </div>
      <p>No code, no charge. Refunds are automatic.</p>
    </section>
  );
}

export default ClosingCta;
