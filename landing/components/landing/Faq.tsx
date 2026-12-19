import { site } from "@/lib/site";

export const HOME_FAQ = [
  {
    q: "What is a virtual phone number?",
    a: "A real mobile number you use online for one sign-up. Enter it where an app asks for your phone number, and the SMS code it sends shows up in Vesmo, so your own number stays private.",
  },
  {
    q: "Can I use a virtual number for WhatsApp?",
    a: "Usually, yes. WhatsApp and some other apps sometimes block numbers they recognise as virtual. If the app refuses the number before a code arrives, choose “Number already used” and your vCredits come back.",
  },
  {
    q: "What if the SMS code never arrives?",
    a: "If no code comes before the number expires, your vCredits go back to your balance automatically. You can also cancel a number for a refund while you wait for its code.",
  },
  {
    q: "Can I use the number again later?",
    a: "No. Each virtual number is for one sign-up and works for a short time, usually 15 to 20 minutes. When you need another code, get a new number.",
  },
  {
    q: "How do I pay?",
    a: "Top up vCredits in your Wallet through Korapay, by card, bank transfer or mobile money depending on your country. Prices are in your local currency where Korapay supports it, otherwise in US dollars.",
  },
  {
    q: "Can I get my vCredits back as cash?",
    a: "No. vCredits are for buying virtual numbers in Vesmo and can't be exchanged for money. If a code doesn't arrive, the vCredits for that number come back automatically.",
  },
  {
    q: "How do I delete my account?",
    a: "Open Account and choose Delete account, on the website or in the app. The Delete account page explains what we erase and what the law makes us keep.",
  },
];

function Plus() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round">
      <path d="M12 5v14M5 12h14" />
    </svg>
  );
}

/**
 * "Questions about virtual SMS": the heading and the support address on one
 * side, the questions on the other. The first is open. Each row's round button
 * turns its + into × with a spring, and the answer opens smoothly where the
 * browser can animate <details>.
 */
export function Faq() {
  return (
    <section id="questions" className="lp-faq lp-sec wrap" aria-labelledby="lp-faq-title">
      <div className="lp-faq-head">
        <h2 id="lp-faq-title" className="lp-h2">
          Questions about virtual SMS
        </h2>
        <p className="lp-fq-more">
          Still stuck? Email <a href={`mailto:${site.supportEmail}`}>{site.supportEmail}</a>.
        </p>
      </div>
      <div className="lp-faq-list">
        {HOME_FAQ.map((f, i) => (
          <details key={f.q} className="lp-fq" open={i === 0}>
            <summary className="lp-fq-q">
              {f.q}
              <span className="lp-fq-x" aria-hidden="true">
                <i>
                  <Plus />
                </i>
                <i>
                  <Plus />
                </i>
              </span>
            </summary>
            <p>{f.a}</p>
          </details>
        ))}
      </div>
    </section>
  );
}
