import { site } from "@/lib/site";
import { homeFigures, type Totals } from "./copy";
import { LandingIcon, type IconName } from "./icons";

/**
 * "Verify any app. Keep your own number.": six reasons to use Vesmo, with the
 * catalog's own figures. Android is named only once the app is on Google Play.
 */
export function WhyVesmo({ totals, playUrl = site.playUrl }: { totals: Totals; playUrl?: string }) {
  const [countries, apps] = homeFigures(totals);
  const items: { icon: IconName; title: string; text: string }[] = [
    { icon: "refund", title: "Refunds are automatic", text: "No code before the timer ends? Your vCredits come back on their own." },
    { icon: "shield", title: "Your own number stays private", text: "Apps see a virtual number. Yours never leaves your phone." },
    { icon: "globe", title: `${countries.value} countries, ${apps.value} apps`, text: "WhatsApp, Telegram, Google and the rest." },
    { icon: "card", title: "Pay in your own money", text: "Card, bank transfer or mobile money, through Korapay." },
    { icon: "wallet", title: "One balance for every app", text: "Top up once, then spend on any app in any country." },
    playUrl
      ? { icon: "devices", title: "On the web and on Android", text: "One account and one balance, wherever you sign in." }
      : { icon: "devices", title: "Works in your browser", text: "On your phone or your computer, with nothing to install." },
  ];
  return (
    <section className="sec lb" aria-labelledby="lb-title">
      <div className="lb-head">
        <h2 id="lb-title">Verify any app. Keep your own number.</h2>
        <p className="lb-sub">A virtual number takes the SMS code for you. Your real number never goes on another app&apos;s list.</p>
      </div>
      <ul className="lb-list">
        {items.map((it) => (
          <li key={it.title}>
            <span className="l-ic">
              <LandingIcon name={it.icon} />
            </span>
            <div>
              <h3>{it.title}</h3>
              <p>{it.text}</p>
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}

export default WhyVesmo;
