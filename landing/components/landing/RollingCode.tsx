"use client";

import { useEffect, useRef, useState } from "react";
import CountryFlag from "@/components/CountryFlag";
import { BrandTile, DEMO_APPS, type DemoApp } from "./demo/brands";
import { Odometer } from "./demo/Odometer";
import { useOnScreen, usePrefersReducedMotion } from "./demo/useDemoLoop";

/** The codes the phone hero rolls through (sample numbers, as in the approved mockup). */
export const CODES: readonly { app: DemoApp; code: string; number: string; iso: string }[] = [
  { app: "whatsapp", code: "482 913", number: "+44 7700 900412", iso: "gb" },
  { app: "telegram", code: "552 108", number: "+1 202 555 0143", iso: "us" },
  { app: "tiktok", code: "731 402", number: "+62 812 5550 1975", iso: "id" },
  { app: "google", code: "306 415", number: "+63 917 555 0148", iso: "ph" },
  { app: "instagram", code: "918 264", number: "+1 438 555 0119", iso: "ca" },
];

/** How long each code stays before the next one rolls in. */
const EVERY_MS = 3400;

/**
 * The phone hero's giant silver code: it rolls to the next app's code every
 * 3.4 s while it is on screen, and a ring pulses as each one lands. With
 * reduced motion it shows the first code and never moves. Decorative.
 */
export function RollingCode() {
  const box = useRef<HTMLDivElement>(null);
  const reduced = usePrefersReducedMotion();
  const onScreen = useOnScreen(box);
  const [i, setI] = useState(0);

  useEffect(() => {
    if (reduced || !onScreen) return;
    const id = setInterval(() => setI((n) => (n + 1) % CODES.length), EVERY_MS);
    return () => clearInterval(id);
  }, [reduced, onScreen]);

  const c = CODES[i];
  return (
    <div ref={box} className="lp-rc" aria-hidden="true">
      <div className="lp-rc-code">
        <div className="lp-rc-rings">
          <i />
          <i />
          <b key={i} className="lp-ring" />
        </div>
        <Odometer value={c.code} className="lp-rc-odo" />
      </div>
      <p key={i} className="lp-rc-cap">
        <BrandTile app={c.app} size={22} />
        <span>
          {DEMO_APPS[c.app].name} code for <b className="num">{c.number}</b>
        </span>
        <CountryFlag iso={c.iso} size={18} />
      </p>
    </div>
  );
}
