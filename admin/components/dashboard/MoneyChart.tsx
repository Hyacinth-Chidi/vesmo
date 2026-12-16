"use client";

import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import type { Series } from "@/lib/types";
import { bucketLabel, resample } from "@/lib/series";
import { formatUSD4Money } from "@/lib/money";
import { easeOut, prefersReducedMotion } from "@/lib/motion";

const IN = "#E8E8E8"; // earnings: silver, solid
const OUT = "#8A8A8A"; // top-ups: muted grey, dashed
const PAD_X = 8;
const PAD_TOP = 14;
const MORPH_MS = 500;

type Lines = { cin: number[]; cout: number[] };

/** A smooth path through points (cubic curves through the midpoints). */
function smooth(pts: [number, number][]): string {
  if (pts.length === 0) return "";
  let d = `M${pts[0][0].toFixed(1)},${pts[0][1].toFixed(1)}`;
  for (let i = 1; i < pts.length; i++) {
    const [x0, y0] = pts[i - 1];
    const [x1, y1] = pts[i];
    const cx = ((x0 + x1) / 2).toFixed(1);
    d += ` C${cx},${y0.toFixed(1)} ${cx},${y1.toFixed(1)} ${x1.toFixed(1)},${y1.toFixed(1)}`;
  }
  return d;
}

function LineKey({ color, dashed }: { color: string; dashed?: boolean }) {
  return (
    <svg width="18" height="6" aria-hidden="true" className="shrink-0">
      <line x1="1" x2="17" y1="3" y2="3" stroke={color} strokeWidth="2" strokeLinecap="round" strokeDasharray={dashed ? "4 3" : undefined} />
    </svg>
  );
}

/** Earnings (silver line over a faded fill) against customer top-ups (dashed grey),
 *  one point per bucket, with a crosshair tooltip on pointer and keyboard. */
export default function MoneyChart({ series, height = 220 }: { series: Series; height?: number }) {
  const uid = useId().replace(/:/g, "");
  const wrap = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(900);
  const [active, setActive] = useState<number | null>(null);

  const target = useMemo<Lines>(() => ({
    cin: series.points.map((p) => p.earnings_usd4),
    cout: series.points.map((p) => p.topups_usd4),
  }), [series]);
  const [drawn, setDrawn] = useState<Lines>(target);
  const drawnRef = useRef<Lines>(target);

  useEffect(() => {
    const el = wrap.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(([e]) => setW(Math.max(280, Math.round(e.contentRect.width))));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  // Ease the line from its old shape into the new one (resampled to match).
  useEffect(() => {
    const from = drawnRef.current;
    if (from === target) return;
    const set = (v: Lines) => { drawnRef.current = v; setDrawn(v); };
    if (prefersReducedMotion() || typeof requestAnimationFrame !== "function") {
      set(target);
      return;
    }
    const a = { cin: resample(from.cin, target.cin.length), cout: resample(from.cout, target.cout.length) };
    const start = performance.now();
    let frame = requestAnimationFrame(function step(now) {
      const t = Math.min(1, (now - start) / MORPH_MS);
      const e = easeOut(t);
      set(t >= 1 ? target : {
        cin: target.cin.map((v, i) => a.cin[i] + (v - a.cin[i]) * e),
        cout: target.cout.map((v, i) => a.cout[i] + (v - a.cout[i]) * e),
      });
      if (t < 1) frame = requestAnimationFrame(step);
    });
    return () => cancelAnimationFrame(frame);
  }, [target]);

  const n = series.points.length;
  const all = [...target.cin, ...target.cout, ...drawn.cin, ...drawn.cout];
  const top = Math.max(1, ...all) * 1.12;
  const bottom = Math.min(0, ...all) * 1.12; // earnings can dip below zero
  const x = (i: number) => (n > 1 ? PAD_X + (i * (w - 2 * PAD_X)) / (n - 1) : w / 2);
  const y = (v: number) => PAD_TOP + ((top - v) / (top - bottom)) * (height - PAD_TOP);
  const inPts = drawn.cin.map((v, i): [number, number] => [x(i), y(v)]);
  const outPts = drawn.cout.map((v, i): [number, number] => [x(i), y(v)]);
  const inPath = smooth(inPts);
  const area = n > 1 ? `${inPath} L${x(n - 1).toFixed(1)},${height} L${x(0).toFixed(1)},${height} Z` : "";

  const sumIn = target.cin.reduce((a, b) => a + b, 0);
  const sumOut = target.cout.reduce((a, b) => a + b, 0);
  const empty = sumIn === 0 && sumOut === 0;
  const ticks = n <= 5 ? series.points.map((_, i) => i) : [0, 1, 2, 3, 4].map((k) => Math.round((k * (n - 1)) / 4));

  function onPointer(e: PointerEvent<SVGSVGElement>) {
    const r = e.currentTarget.getBoundingClientRect();
    if (r.width === 0 || n === 0) return;
    const px = ((e.clientX - r.left) / r.width) * w;
    const i = n > 1 ? Math.round(((px - PAD_X) / (w - 2 * PAD_X)) * (n - 1)) : 0;
    setActive(Math.min(n - 1, Math.max(0, i)));
  }

  function onKey(e: KeyboardEvent<HTMLDivElement>) {
    if (n === 0) return;
    const cur = active ?? 0;
    const next = { ArrowRight: cur + 1, ArrowLeft: cur - 1, Home: 0, End: n - 1 }[e.key];
    if (next !== undefined) {
      e.preventDefault();
      setActive(Math.min(n - 1, Math.max(0, next)));
    } else if (e.key === "Escape") {
      setActive(null);
    }
  }

  const p = active !== null ? series.points[active] : null;
  const tipLeft = active !== null ? (x(active) / w) * 100 : 0;
  const tipShift = tipLeft < 14 ? "0%" : tipLeft > 86 ? "-100%" : "-50%";

  return (
    <div>
      <div ref={wrap} role="group" aria-label="Money chart" tabIndex={0} onKeyDown={onKey}
        onFocus={() => setActive((a) => a ?? 0)} onBlur={() => setActive(null)}
        className="relative rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-[var(--line)]">
        <svg role="img" aria-label={`Earnings ${formatUSD4Money(sumIn)} and top-ups ${formatUSD4Money(sumOut)}, by ${series.bucket}`}
          viewBox={`0 0 ${w} ${height}`} width="100%" height={height} preserveAspectRatio="none"
          onPointerMove={onPointer} onPointerLeave={() => setActive(null)} className="block touch-pan-y">
          <defs>
            <linearGradient id={`fill${uid}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" stopColor={IN} stopOpacity="0.26" />
              <stop offset="1" stopColor={IN} stopOpacity="0" />
            </linearGradient>
            <linearGradient id={`line${uid}`} x1="0" y1="0" x2="1" y2="0">
              <stop offset="0" stopColor="#BDBDBD" />
              <stop offset="0.5" stopColor="#F4F4F4" />
              <stop offset="1" stopColor="#CFCFCF" />
            </linearGradient>
          </defs>
          {[0.25, 0.5, 0.75].map((f) => (
            <line key={f} x1="0" x2={w} y1={height * f} y2={height * f} stroke="#1c1c1c" vectorEffect="non-scaling-stroke" />
          ))}
          {area && <path d={area} fill={`url(#fill${uid})`} />}
          {n > 1 ? (
            <>
              <path d={smooth(outPts)} fill="none" stroke={OUT} strokeWidth="2" strokeDasharray="5 5" vectorEffect="non-scaling-stroke" />
              <path d={inPath} fill="none" stroke={`url(#line${uid})`} strokeWidth="2" vectorEffect="non-scaling-stroke" />
            </>
          ) : n === 1 && (
            <>
              <circle cx={outPts[0][0]} cy={outPts[0][1]} r="4" fill={OUT} />
              <circle cx={inPts[0][0]} cy={inPts[0][1]} r="4" fill={IN} />
            </>
          )}
          {active !== null && (
            <>
              <line x1={x(active)} x2={x(active)} y1="0" y2={height} stroke="#3a3a3a" strokeDasharray="3 3" vectorEffect="non-scaling-stroke" />
              <circle cx={x(active)} cy={y(target.cout[active])} r="3.5" fill={OUT} stroke="#000" strokeWidth="2" />
              <circle cx={x(active)} cy={y(target.cin[active])} r="4.5" fill="#F4F4F4" stroke="#000" strokeWidth="2" />
            </>
          )}
        </svg>
        {empty && (
          <p className="pointer-events-none absolute inset-0 grid place-items-center text-sm text-[var(--muted)]">
            No earnings or top-ups in this period
          </p>
        )}
        {p && (
          <div role="tooltip" style={{ left: `${tipLeft}%`, transform: `translateX(${tipShift})` }}
            className="pointer-events-none absolute -top-2 z-10 grid min-w-44 gap-1 rounded-xl bg-[#1a1a1a] px-3 py-2 text-xs shadow-[0_10px_30px_rgba(0,0,0,.6)] ring-1 ring-[#2c2c2c]">
            <span className="font-semibold text-[var(--text)]">{bucketLabel(p.at, series.bucket)}</span>
            <span className="flex items-center gap-2"><LineKey color={IN} /><b className="tabular-nums text-[var(--text)]">{formatUSD4Money(p.earnings_usd4)}</b><span className="text-[var(--muted)]">Earnings</span></span>
            <span className="flex items-center gap-2"><LineKey color={OUT} dashed /><b className="tabular-nums text-[var(--text)]">{formatUSD4Money(p.topups_usd4)}</b><span className="text-[var(--muted)]">Top-ups</span></span>
            <span className="flex items-center gap-2 pl-[26px]"><b className="tabular-nums text-[var(--text)]">{formatUSD4Money(p.spend_usd4)}</b><span className="text-[var(--muted)]">5SIM spend</span></span>
          </div>
        )}
      </div>
      <div className="mt-2 flex items-center justify-between gap-4 text-[11.5px] text-[#5c5c5c]">
        {ticks.map((i) => <span key={i}>{series.points[i] ? bucketLabel(series.points[i].at, series.bucket) : ""}</span>)}
      </div>
      <ul aria-label="Legend" className="mt-3 flex items-center gap-5 text-xs text-[var(--muted)]">
        <li className="flex items-center gap-2"><LineKey color={IN} />Earnings</li>
        <li className="flex items-center gap-2"><LineKey color={OUT} dashed />Top-ups</li>
      </ul>
      {/* sr-only goes on a box around the table: tables ignore its clipping, so
          an sr-only table still made the page taller than its content. */}
      <div className="sr-only">
      <table>
        <caption>Earnings and top-ups by {series.bucket}</caption>
        <thead><tr><th scope="col">When</th><th scope="col">Earnings</th><th scope="col">Top-ups</th><th scope="col">5SIM spend</th></tr></thead>
        <tbody>
          {series.points.map((pt) => (
            <tr key={pt.at}><th scope="row">{bucketLabel(pt.at, series.bucket)}</th><td>{formatUSD4Money(pt.earnings_usd4)}</td>
              <td>{formatUSD4Money(pt.topups_usd4)}</td><td>{formatUSD4Money(pt.spend_usd4)}</td></tr>
          ))}
        </tbody>
      </table>
      </div>
    </div>
  );
}
