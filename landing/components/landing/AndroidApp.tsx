import AppLogo from "@/components/AppLogo";
import PlayButton from "@/components/PlayButton";
import { SimCard } from "@/components/SimCard";
import { site } from "@/lib/site";
import { LandingIcon, type IconName } from "./icons";

const POINTS: { icon: IconName; text: string }[] = [
  { icon: "bell", text: "A notification when your code arrives" },
  { icon: "refund", text: "Refunds and your history in one place" },
  { icon: "card", text: "Top up with card, bank or mobile money" },
];

/** "Vesmo on your phone": shown only once the app is on Google Play. */
export function AndroidApp({ url = site.playUrl }: { url?: string }) {
  if (!url) return null;
  return (
    <section id="android" className="lp-android lp-sec wrap" aria-labelledby="lp-android-title">
      <div className="lp-android-text">
        <h2 id="lp-android-title" className="lp-h2">
          Vesmo on your phone
        </h2>
        <p className="lp-sub">The same account and the same balance, in an app built for it.</p>
        <ul className="lp-android-points">
          {POINTS.map((p) => (
            <li key={p.text}>
              <span className="lp-tile">
                <LandingIcon name={p.icon} />
              </span>
              {p.text}
            </li>
          ))}
        </ul>
        <PlayButton url={url} />
      </div>
      <div className="la-phone" aria-hidden>
        <div className="la-screen">
          <SimCard compact phone="+44 7700 900412" service="Telegram" code="482913" caption="Code arrived" />
          <ul className="la-apps">
            {[["whatsapp", "WhatsApp"], ["telegram", "Telegram"], ["google", "Google"]].map(([slug, name]) => (
              <li key={slug}>
                <AppLogo slug={slug} name={name} size={30} />
                <span>{name}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </section>
  );
}

export default AndroidApp;
