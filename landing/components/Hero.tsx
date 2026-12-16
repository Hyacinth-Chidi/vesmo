import PlayButton from "./PlayButton";
import AppLogo from "./AppLogo";

/** The SIM card with a WhatsApp code landing digit by digit: the page's one animation. */
function Stage() {
  const digits = ["4", "8", "2", "9", "1", "3"];
  return (
    <div className="stage" aria-hidden>
      <div className="sim">
        <div className="sim-brand">vesmo</div>
        <div className="chip" />
        <div className="sim-time">Time left<b className="num">16:48</b></div>
        <div className="sim-num num">+44 7700 900461</div>
        <div className="sim-sub">WhatsApp in United Kingdom</div>
      </div>
      <div className="codecard">
        <div className="from"><AppLogo slug="whatsapp" name="WhatsApp" size={30} />Code from WhatsApp, just now</div>
        <div className="code">
          {digits.map((d, i) => (
            <i key={i} style={{ animationDelay: `${1 + i * 0.08 + (i >= 3 ? 0.06 : 0)}s` }}>{d}</i>
          ))}
        </div>
        <p>“Your WhatsApp code: 482-913. Don&apos;t share this code with others.”</p>
        <div className="copy">Copy code</div>
      </div>
    </div>
  );
}

export default function Hero() {
  return (
    <section className="hero wrap">
      <div>
        <h1>A number for every app that needs to text&nbsp;you.</h1>
        <p className="lead">
          Pick WhatsApp, Telegram or any of 1,600 apps, choose a country, and the code shows up on your screen in seconds.
          If no code comes, your vCredits come back.
        </p>
        <div className="ctas">
          <PlayButton />
          <a className="ghost" href="#prices">See prices</a>
        </div>
        <dl className="facts">
          <div><dt className="num">1,600+</dt><dd>apps</dd></div>
          <div><dt className="num">150+</dt><dd>countries</dd></div>
          <div><dt className="num">Local</dt><dd>pay in your currency</dd></div>
        </dl>
      </div>
      <Stage />
    </section>
  );
}
