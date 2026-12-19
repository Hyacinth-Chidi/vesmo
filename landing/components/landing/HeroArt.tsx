"use client";

import { type CSSProperties, useRef } from "react";
import { BrandTile, type DemoApp } from "./demo/brands";
import { DemoPhone } from "./demo/DemoPhone";
import { Coin, DemoFlag } from "./demo/parts";
import { useDemoLoop } from "./demo/useDemoLoop";

type Thing = { kind: "tile"; app: DemoApp } | { kind: "flag"; iso: string } | { kind: "coin" };

/**
 * The silver objects around the hero phone (the approved mockup's table):
 * where each sits from the phone's centre, its size, its blur (the far ones),
 * and how long one bob takes.
 */
const ORBIT: (Thing & { x: number; y: number; s: number; blur: number; dur: number })[] = [
  { kind: "tile", app: "whatsapp", x: -250, y: -205, s: 1, blur: 0, dur: 7 },
  { kind: "coin", x: 238, y: -238, s: 0.9, blur: 0, dur: 8 },
  { kind: "flag", iso: "gb", x: 262, y: -48, s: 1, blur: 0, dur: 6.5 },
  { kind: "tile", app: "telegram", x: -286, y: 4, s: 0.85, blur: 1.4, dur: 8.5 },
  { kind: "tile", app: "tiktok", x: 252, y: 152, s: 0.95, blur: 0, dur: 7.5 },
  { kind: "flag", iso: "id", x: -246, y: 196, s: 0.9, blur: 0, dur: 9 },
  { kind: "tile", app: "google", x: -112, y: -338, s: 0.62, blur: 2.2, dur: 10 },
  { kind: "flag", iso: "us", x: 124, y: -338, s: 0.55, blur: 2.6, dur: 9.5 },
  { kind: "tile", app: "instagram", x: 156, y: 334, s: 0.66, blur: 1.8, dur: 8 },
  { kind: "coin", x: -152, y: 338, s: 0.6, blur: 2.4, dur: 11 },
];

/**
 * The computer hero's right column: the app running in a phone, on its own
 * loop, with app tiles, flag coins and V coins bobbing around it.
 */
export function HeroArt() {
  const ref = useRef<HTMLDivElement>(null);
  const { at } = useDemoLoop(ref);
  return (
    <div ref={ref} className="lp-art" aria-hidden="true">
      <div className="lp-art-glow" />
      <div className="lp-orb">
        {ORBIT.map((o, i) => {
          const style = {
            "--x": `${o.x}px`,
            "--y": `${o.y}px`,
            "--s": String(o.s),
            "--b": `${o.blur}px`,
            "--d": `${o.dur}s`,
            "--dl": `${-i * 700}ms`,
          } as CSSProperties;
          return (
            <span key={`${o.x},${o.y}`} className={o.blur > 0 ? "lp-ob lp-far" : "lp-ob"} style={style}>
              {o.kind === "tile" ? <BrandTile app={o.app} size={52} /> : o.kind === "flag" ? <DemoFlag iso={o.iso} size={44} /> : <Coin size={48} />}
            </span>
          );
        })}
      </div>
      <div className="lp-art-phone">
        <DemoPhone at={at} />
      </div>
    </div>
  );
}
