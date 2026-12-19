import type { ReactNode } from "react";
import { BrandTile } from "./demo/brands";
import { LandingIcon } from "./icons";

const USES: { obj: ReactNode; title: string; text: string }[] = [
  {
    obj: (
      <span className="lp-minisim">
        <i />
      </span>
    ),
    title: "Sign up without your personal number",
    text: "Keep your real number off another app's database.",
  },
  {
    obj: (
      <>
        <BrandTile app="whatsapp" size={48} />
        <BrandTile app="telegram" size={48} />
      </>
    ),
    title: "Run a second account",
    text: "A separate WhatsApp or Telegram for work or a side business.",
  },
  { obj: <span className="lp-minicode num">482 913</span>, title: "Test your own app's sign-up", text: "Developers check SMS verification with real numbers." },
  {
    obj: (
      <span className="lp-tile">
        <LandingIcon name="tag" />
      </span>
    ),
    title: "Sell online privately",
    text: "List on marketplaces without handing out your number.",
  },
];

/** "What people use Vesmo for": four everyday uses, each with a small silver object. */
export function UseCases() {
  return (
    <section className="lp-uses lp-sec wrap" aria-labelledby="lp-uses-title">
      <h2 id="lp-uses-title" className="lp-h2">
        What people use Vesmo for
      </h2>
      <ul className="lp-use-list">
        {USES.map((u) => (
          <li key={u.title}>
            <div className="lp-use-obj" aria-hidden="true">
              {u.obj}
            </div>
            <h3>{u.title}</h3>
            <p>{u.text}</p>
          </li>
        ))}
      </ul>
    </section>
  );
}

export default UseCases;
