import SiteNav from "@/components/SiteNav";
import SiteFooter from "@/components/SiteFooter";
import Hero from "@/components/Hero";
import VCoin from "@/components/VCoin";
import AppLogo from "@/components/AppLogo";
import Flag from "@/components/Flag";
import PricesSection from "@/components/PricesSection";

const faq = [
  { q: "Can I use the number again later?", a: "No. Each number is for one sign-up and works for a short time, usually 15 to 20 minutes. When you need another code, buy a new number." },
  { q: "What if the app says the number is already used?", a: "Before a code arrives, tap “Number already used” on the number screen. Your vCredits come back straight away." },
  { q: "How do I pay?", a: "Open the Wallet tab and buy a vCredit pack through Korapay, by card, bank transfer or mobile money depending on your country. Prices are in your local currency where Korapay supports it, otherwise in US dollars." },
  { q: "Can I get my vCredits back as cash?", a: "No. vCredits are for buying numbers in Vesmo and can't be exchanged for money. If a code doesn't arrive, the vCredits for that number come back automatically." },
  { q: "How do I delete my account?", a: "In the app, open Account and tap Delete account. The Delete account page explains what we erase and what the law makes us keep." },
];

export default function Home() {
  return (
    <>
      <SiteNav />
      <main>
        <Hero />

        <section id="how" className="sec wrap">
          <h2>Three taps to a code</h2>
          <p className="sub">No SIM to buy, no number to give away. The number is yours until the code arrives.</p>
          <div className="steps">
            <article className="step">
              <span className="k num">1</span>
              <h3>Pick the app</h3>
              <p>Search any app or website that sends a code by SMS.</p>
              <div className="mini">
                <div className="mrow"><AppLogo slug="whatsapp" name="WhatsApp" /><span className="x">WhatsApp<small>134 countries</small></span><span className="p"><VCoin />40</span></div>
                <div className="mrow"><AppLogo slug="telegram" name="Telegram" /><span className="x">Telegram<small>121 countries</small></span><span className="p"><VCoin />37</span></div>
              </div>
            </article>
            <article className="step">
              <span className="k num">2</span>
              <h3>Choose a country</h3>
              <p>See each country&apos;s price and how often its codes arrive.</p>
              <div className="mini">
                <div className="mrow"><Flag iso="gb" /><span className="x">United Kingdom<small>+44, 41% success</small></span><span className="p"><VCoin />302</span></div>
                <div className="mrow"><Flag iso="ng" /><span className="x">Nigeria<small>+234, 33% success</small></span><span className="p"><VCoin />96</span></div>
              </div>
            </article>
            <article className="step">
              <span className="k num">3</span>
              <h3>Copy the code</h3>
              <p>It lands on the number screen. Copy it into the app and you&apos;re in.</p>
              <div className="mini mini-code">
                <small>Code from WhatsApp</small>
                <span className="num">482 913</span>
              </div>
            </article>
          </div>
        </section>

        <PricesSection />

        <section className="sec wrap two">
          <div>
            <h2>Fair by design</h2>
            <ul className="promise">
              <li><b>No code, no charge</b><span>If the code doesn&apos;t come before time runs out, your vCredits go straight back.</span></li>
              <li><b>See the price first</b><span>The exact price is on screen before you buy. It never changes after.</span></li>
              <li><b>Your own number stays private</b><span>Apps see the Vesmo number, not yours.</span></li>
            </ul>
          </div>
          <div id="questions">
            <h2>Questions</h2>
            <div className="faq">
              {faq.map((f) => (
                <details key={f.q}>
                  <summary>{f.q}</summary>
                  <p>{f.a}</p>
                </details>
              ))}
            </div>
          </div>
        </section>
      </main>
      <SiteFooter />
    </>
  );
}
