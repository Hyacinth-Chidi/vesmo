"use client";

import { type RefObject, useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { EVENTS, LOOP_MS, STILL_AT } from "./timeline";

/** Whether a media query matches, kept live. False on the server and where matchMedia is missing. */
export function useMediaQuery(query: string): boolean {
  const subscribe = useCallback(
    (onChange: () => void) => {
      if (typeof window.matchMedia !== "function") return () => {};
      const mq = window.matchMedia(query);
      mq.addEventListener?.("change", onChange);
      return () => mq.removeEventListener?.("change", onChange);
    },
    [query],
  );
  return useSyncExternalStore(
    subscribe,
    () => typeof window.matchMedia === "function" && window.matchMedia(query).matches,
    () => false,
  );
}

export function usePrefersReducedMotion(): boolean {
  return useMediaQuery("(prefers-reduced-motion: reduce)");
}

function subscribeTab(onChange: () => void) {
  document.addEventListener("visibilitychange", onChange);
  return () => document.removeEventListener("visibilitychange", onChange);
}

/**
 * True while at least `threshold` of the element is on screen and the tab is
 * visible. False where there is no IntersectionObserver, so loops stay off.
 */
export function useOnScreen(ref: RefObject<Element | null>, threshold = 0.25): boolean {
  const [inView, setInView] = useState(false);
  const tabVisible = useSyncExternalStore(subscribeTab, () => document.visibilityState === "visible", () => false);
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof IntersectionObserver === "undefined") return;
    const io = new IntersectionObserver(
      (entries) => {
        for (const e of entries) setInView(e.isIntersecting);
      },
      { threshold },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [ref, threshold]);
  return inView && tabVisible;
}

const noSubscribe = () => () => {};
const canObserve = () => typeof IntersectionObserver !== "undefined";

export type DemoLoop = {
  /** The start of the event the run is at (see EVENTS). */
  at: number;
  /** How many times the run has started over since it began. */
  cycle: number;
  /** True when the demo shows one still frame: reduced motion, or no IntersectionObserver. */
  still: boolean;
  /** True while the run is going: on screen, with the tab visible. */
  playing: boolean;
  /** Starts the run again from home. */
  restart: () => void;
};

/**
 * The demo's clock. It runs only while `ref`'s element is on screen and the tab
 * is visible, waking once per event, and starts from home each time it comes
 * back. With reduced motion it stays on the code-arrived moment and never
 * starts a timer.
 */
export function useDemoLoop(ref: RefObject<Element | null>): DemoLoop {
  const reduced = usePrefersReducedMotion();
  const observable = useSyncExternalStore(noSubscribe, canObserve, () => true);
  const onScreen = useOnScreen(ref);
  const still = reduced || !observable;
  const running = !still && onScreen;
  const [clock, setClock] = useState({ at: 0, cycle: 0 });
  const [run, setRun] = useState(0);

  useEffect(() => {
    if (!running) return;
    let i = 0;
    let cycle = 0;
    let timer: ReturnType<typeof setTimeout>;
    const wake = () => {
      const next = (i + 1) % EVENTS.length;
      const wait = (next === 0 ? LOOP_MS : EVENTS[next]) - EVENTS[i];
      timer = setTimeout(() => {
        i = next;
        if (i === 0) cycle += 1;
        setClock({ at: EVENTS[i], cycle });
        wake();
      }, wait);
    };
    wake();
    return () => {
      clearTimeout(timer);
      setClock({ at: 0, cycle: 0 });
    };
  }, [running, run]);

  const restart = useCallback(() => setRun((n) => n + 1), []);
  if (still) return { at: STILL_AT, cycle: 0, still: true, playing: false, restart };
  return { at: clock.at, cycle: clock.cycle, still: false, playing: running, restart };
}
