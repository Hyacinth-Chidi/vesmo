"use client";

import { useEffect, useRef, useState } from "react";
import { DemoBrowser } from "./demo/DemoBrowser";
import { DemoPhone } from "./demo/DemoPhone";
import { DemoIcon } from "./demo/parts";
import { phaseAt, stepAt } from "./demo/timeline";
import { useDemoLoop, useMediaQuery } from "./demo/useDemoLoop";

const STEPS = [
  { title: "Choose the app and a country", text: "Prices show before you pay. Top up once with card, bank transfer or mobile money." },
  { title: "Use your virtual number", text: "Enter it where the app asks for a phone number to send the code." },
  { title: "Read the SMS code here", text: "It appears the moment the SMS arrives. If no code comes before the number expires, your vCredits come back." },
];

type View = "app" | "web";

/** The width of the computer stage: the browser plus the phone overlapping it. */
const SCENE_W = 1010;

/**
 * "How to receive SMS online", shown: the mobile app and the website each do
 * the whole job on a 12-second loop, with the three steps lighting up under
 * them. Computers start on the website (the hero already plays the app),
 * phones on the app; the view flips after each run until someone picks one.
 */
export function Stage() {
  const dev = useRef<HTMLDivElement>(null);
  const { at, cycle, still, playing, restart } = useDemoLoop(dev);
  const desk = useMediaQuery("(min-width: 900px)");
  const [picked, setPicked] = useState<View | null>(null);
  const [picks, setPicks] = useState(0);

  const base: View = desk ? "web" : "app";
  const view: View = picked ?? (cycle % 2 === 1 ? (base === "app" ? "web" : "app") : base);
  const phase = phaseAt(at);
  const resting = phase === "fade" || phase === "reset";
  const step = stepAt(at);

  // Scale the computer stage down to fit narrower windows.
  useEffect(() => {
    const el = dev.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(() => {
      el.style.setProperty("--fit", String(Math.min(1, el.clientWidth / SCENE_W)));
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const choose = (v: View) => {
    setPicked(v);
    setPicks((n) => n + 1);
    restart();
  };

  // The steps follow the run. They rest while it is paused, so the first
  // bar fills from empty when the run starts again.
  const stepClass = (i: number) => {
    if (still) return "lp-stp lp-done";
    if (!playing || resting) return "lp-stp";
    if (i < step) return "lp-stp lp-done";
    return i === step ? "lp-stp lp-on" : "lp-stp";
  };

  return (
    <section id="how" className="lp-stage wrap" data-view={view} aria-labelledby="lp-how-title">
      <div className="lp-st-glow" aria-hidden="true" />
      <h2 id="lp-how-title" className="sr-only">
        How to receive SMS online
      </h2>
      <div className="lp-sw" role="group" aria-label="Show the demo for">
        <span className="lp-sw-cap" aria-hidden="true" />
        <button type="button" aria-pressed={view === "app"} onClick={() => choose("app")}>
          <DemoIcon name="phone" />
          Mobile app
        </button>
        <button type="button" aria-pressed={view === "web"} onClick={() => choose("web")}>
          <DemoIcon name="globe" />
          Website
        </button>
      </div>
      <div className="lp-st-dev" ref={dev}>
        <div className="lp-st-scene">
          <div className="lp-st-web">
            <div className="lp-st-browser">
              <DemoBrowser at={view === "web" ? at : 0} />
            </div>
            <div className="lp-st-webphone">
              <DemoPhone web at={view === "web" ? at : 0} />
            </div>
          </div>
          <div className="lp-st-phone">
            <DemoPhone at={view === "app" ? at : 0} />
          </div>
        </div>
      </div>
      <ol key={picks} className="lp-st-steps">
        {STEPS.map((s, i) => (
          <li key={s.title} className={stepClass(i)}>
            <i className="lp-bar" aria-hidden="true" />
            <div className="lp-stp-head">
              <span className="lp-stp-n num" data-n={i + 1} aria-hidden="true">
                {i + 1}
              </span>
              <h3>{s.title}</h3>
            </div>
            <p>{s.text}</p>
          </li>
        ))}
      </ol>
    </section>
  );
}
