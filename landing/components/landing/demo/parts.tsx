"use client";

import { type CSSProperties, type ReactNode, useEffect, useState } from "react";
import { BrandTile } from "./brands";

const S = { fill: "none", stroke: "currentColor", strokeLinecap: "round", strokeLinejoin: "round" } as const;

const ICONS = {
  search: (
    <>
      <circle cx="11" cy="11" r="6.5" {...S} strokeWidth="2" />
      <path d="m16 16 4.5 4.5" {...S} strokeWidth="2" />
    </>
  ),
  back: <path d="M14.5 5.5 8 12l6.5 6.5" {...S} strokeWidth="2.2" />,
  close: <path d="M6 6l12 12M18 6 6 18" {...S} strokeWidth="2.2" />,
  chat: <path d="M5 5h14a1.5 1.5 0 0 1 1.5 1.5v9A1.5 1.5 0 0 1 19 17h-9l-4.5 3.5V17H5a1.5 1.5 0 0 1-1.5-1.5v-9A1.5 1.5 0 0 1 5 5z" {...S} strokeWidth="1.8" />,
  plus: <path d="M12 5v14M5 12h14" {...S} strokeWidth="2.2" />,
  phone: <rect x="7" y="3" width="10" height="18" rx="2.2" {...S} strokeWidth="2" />,
  lines: <path d="M5 7h14M5 12h14M5 17h9" {...S} strokeWidth="2" />,
  home: <path d="M4 11 12 4l8 7v8.5a.5.5 0 0 1-.5.5H15v-6H9v6H4.5a.5.5 0 0 1-.5-.5z" fill="currentColor" />,
  wallet: (
    <>
      <rect x="3.5" y="6" width="17" height="13" rx="2" {...S} strokeWidth="1.9" />
      <path d="M14 11h6.5v4H14a2 2 0 0 1 0-4z" {...S} strokeWidth="1.9" />
    </>
  ),
  user: (
    <>
      <circle cx="12" cy="8.5" r="3.5" {...S} strokeWidth="1.9" />
      <path d="M5 20c.8-3.6 3.6-5.5 7-5.5s6.2 1.9 7 5.5" {...S} strokeWidth="1.9" />
    </>
  ),
  lock: (
    <>
      <rect x="6" y="10.5" width="12" height="9" rx="2" fill="currentColor" />
      <path d="M8.5 10.5V8a3.5 3.5 0 0 1 7 0v2.5" {...S} strokeWidth="2" />
    </>
  ),
  tick: <path d="m6 12.5 4 4 8-9" {...S} strokeWidth="2.6" />,
  signal: <path d="M4 18h2v-3H4zm4 0h2v-6H8zm4 0h2V9h-2zm4 0h2V6h-2z" fill="currentColor" />,
  wifi: (
    <>
      <path d="M7.8 13.6a6 6 0 0 1 8.4 0M4.9 10.7a10 10 0 0 1 14.2 0" {...S} strokeWidth="2" />
      <circle cx="12" cy="17" r="1.7" fill="currentColor" />
    </>
  ),
  batt: (
    <>
      <rect x="3" y="8" width="16" height="9" rx="2" {...S} strokeWidth="1.6" />
      <rect x="5" y="10" width="10" height="5" rx="1" fill="currentColor" />
      <path d="M20.5 11v3" {...S} strokeWidth="1.6" />
    </>
  ),
  globe: (
    <>
      <circle cx="12" cy="12" r="8.5" {...S} strokeWidth="1.8" />
      <path d="M3.5 12h17M12 3.5c2.5 2.6 3.6 5.4 3.6 8.5s-1.1 5.9-3.6 8.5c-2.5-2.6-3.6-5.4-3.6-8.5S9.5 6.1 12 3.5z" {...S} strokeWidth="1.8" />
    </>
  ),
  cursor: <path d="M5 3.5 18.5 13l-6.3.9 3.6 6.4-2.6 1.4-3.6-6.4L5 19.5z" fill="#fff" stroke="#000" strokeWidth="1.4" strokeLinejoin="round" />,
} satisfies Record<string, ReactNode>;

export type DemoIconName = keyof typeof ICONS;

/** The demo's line icons, on a 24 × 24 box. Decorative. */
export function DemoIcon({ name }: { name: DemoIconName }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true">
      {ICONS[name]}
    </svg>
  );
}

/** A silver V coin. */
export function Coin({ size }: { size: number }) {
  return (
    <span className="lp-coin" style={{ "--cs": `${size}px` } as CSSProperties}>
      V
    </span>
  );
}

/** A round flag in a thin silver ring. */
export function DemoFlag({ iso, size, ring = true }: { iso: string; size: number; ring?: boolean }) {
  // eslint-disable-next-line @next/next/no-img-element -- static export; flags are plain SVG files
  const img = <img className="lp-fc" src={`/flags/${iso}.svg`} width={size} height={size} alt="" />;
  return ring ? <span className="lp-fcoin">{img}</span> : img;
}

/** The SIM chip's split V, drawn alone for the small chips on the cards. */
export function ChipV() {
  return (
    <svg viewBox="34 46 31 24" aria-hidden="true">
      <path d="M34.79 46.04H43.29L47.71 57.6L49.75 65.08L51.79 57.6L56.21 46.04H59.95L64.71 50.8L54.17 69.84H45.33Z" fill="#111" />
    </svg>
  );
}

/** Where the number's countdown starts: 19:58 left of its 20 minutes. */
const START_S = 1198;

function clock(s: number) {
  const m = Math.floor(s / 60);
  const r = s % 60;
  return `${m}:${r < 10 ? "0" : ""}${r}`;
}

/** The number's countdown. It ticks once a second while `running`, and starts over when it mounts again. */
export function Countdown({ running }: { running: boolean }) {
  const [left, setLeft] = useState(START_S);
  useEffect(() => {
    if (!running) return;
    const id = setInterval(() => setLeft((s) => s - 1), 1000);
    return () => clearInterval(id);
  }, [running]);
  return <b className="lp-cd num">{clock(left)}</b>;
}

/** The countdown as drawn before the number exists. */
export function CountdownAtRest() {
  return <b className="lp-cd num">{clock(START_S)}</b>;
}

/** The toast that drops in when the code arrives, then turns into "Code copied". */
export function DemoToast({ tile }: { tile: number }) {
  return (
    <div className="lp-toast">
      <span className="lp-t-a">
        <BrandTile app="whatsapp" size={tile} />
        <span>
          <small>WhatsApp, now</small>Your code is <b className="num">482 913</b>
        </span>
      </span>
      <span className="lp-t-b">
        <span className="lp-tick">
          <DemoIcon name="tick" />
        </span>
        Code copied
      </span>
    </div>
  );
}
