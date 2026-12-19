"use client";

import { useLayoutEffect, useRef } from "react";
import { usePrefersReducedMotion } from "./useDemoLoop";

/** How long one digit's roll takes, plus a little, before it settles (CSS: .lp-odo-strip). */
const ROLL_MS = 950;
const STAGGER_MS = 60;

function settle(strip: HTMLElement, digit: number) {
  strip.style.transition = "none";
  strip.style.transitionDelay = "";
  strip.style.transform = `translateY(-${10 + digit}em)`;
  void strip.offsetWidth; // apply the jump before transitions come back
  strip.style.transition = "";
}

/**
 * Digits that roll like a meter. Each window holds a strip of 0–9 three times
 * (drawn by CSS, so the page's text stays clean) and normally shows the middle
 * copy. A new value rolls each strip forward through a full turn onto the
 * third copy, staggered left to right, then settles back on the middle copy.
 * With `roll` off, or when the visitor prefers reduced motion, the digits
 * jump. A space in `value` is a gap.
 */
export function Odometer({ value, roll = true, className }: { value: string; roll?: boolean; className?: string }) {
  const box = useRef<HTMLSpanElement>(null);
  const shown = useRef(value);
  const reduced = usePrefersReducedMotion();
  const rolls = roll && !reduced;

  useLayoutEffect(() => {
    if (shown.current === value) return;
    shown.current = value;
    const strips = Array.from(box.current?.querySelectorAll<HTMLElement>(".lp-odo-strip") ?? []);
    const digits = value.replace(/ /g, "");
    const timers: ReturnType<typeof setTimeout>[] = [];
    strips.forEach((strip, i) => {
      const d = Number(digits[i] ?? 0);
      if (!rolls) {
        settle(strip, d);
        return;
      }
      strip.style.transitionDelay = `${i * STAGGER_MS}ms`;
      strip.style.transform = `translateY(-${20 + d}em)`;
      timers.push(setTimeout(() => settle(strip, d), ROLL_MS + i * STAGGER_MS));
    });
    return () => timers.forEach(clearTimeout);
  }, [value, rolls]);

  return (
    <span ref={box} className={className ? `lp-odo ${className}` : "lp-odo"} data-value={value}>
      {value.split("").map((ch, i) =>
        ch === " " ? (
          <span key={i} className="lp-odo-gap" />
        ) : (
          <span key={i} className="lp-odo-d">
            <span className="lp-odo-strip" style={{ transform: `translateY(-${10 + Number(ch)}em)` }} />
          </span>
        ),
      )}
    </span>
  );
}
