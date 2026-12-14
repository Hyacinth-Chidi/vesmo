"use client";

import { useEffect, useRef, useState } from "react";
import { easeOut, prefersReducedMotion } from "@/lib/motion";

/** A figure that rolls from its old value to a new one, the way a balance
 *  settles on an iPhone. Shows the new value at once under reduced motion. */
export default function RollingNumber({ value, format, durationMs = 600, className = "" }:
  { value: number; format: (n: number) => string; durationMs?: number; className?: string }) {
  const [shown, setShown] = useState(value);
  const shownRef = useRef(value);

  useEffect(() => {
    const from = shownRef.current;
    if (from === value) return;
    const set = (v: number) => { shownRef.current = v; setShown(v); };
    if (prefersReducedMotion() || typeof requestAnimationFrame !== "function") {
      set(value);
      return;
    }
    const start = performance.now();
    let frame = requestAnimationFrame(function step(now) {
      const t = Math.min(1, (now - start) / durationMs);
      set(t >= 1 ? value : from + (value - from) * easeOut(t));
      if (t < 1) frame = requestAnimationFrame(step);
    });
    return () => cancelAnimationFrame(frame);
  }, [value, durationMs]);

  return <span className={`tabular-nums ${className}`}>{format(shown)}</span>;
}
