import { act } from "@testing-library/react";
import { vi } from "vitest";

/**
 * Replaces IntersectionObserver (jsdom has none) with one the test controls.
 * Observed elements start on screen or off it; `setVisible` moves them all.
 * Like the real one, it reports each element once when observing starts.
 */
export function stubIntersection(visible = true): { setVisible(v: boolean): void } {
  let onScreen = visible;
  const observers = new Set<FakeObserver>();

  class FakeObserver {
    readonly root = null;
    readonly rootMargin = "0px";
    readonly thresholds = [0];
    private readonly els = new Set<Element>();
    private readonly cb: IntersectionObserverCallback;

    constructor(cb: IntersectionObserverCallback) {
      this.cb = cb;
      observers.add(this);
    }
    observe(el: Element) {
      this.els.add(el);
      this.report([el]);
    }
    unobserve(el: Element) {
      this.els.delete(el);
    }
    disconnect() {
      this.els.clear();
      observers.delete(this);
    }
    takeRecords(): IntersectionObserverEntry[] {
      return [];
    }
    report(els: Element[] = [...this.els]) {
      if (els.length === 0) return;
      const entries = els.map((target) => {
        const rect = target.getBoundingClientRect();
        return {
          target,
          isIntersecting: onScreen,
          intersectionRatio: onScreen ? 1 : 0,
          boundingClientRect: rect,
          intersectionRect: rect,
          rootBounds: null,
          time: 0,
        } as IntersectionObserverEntry;
      });
      this.cb(entries, this as unknown as IntersectionObserver);
    }
  }

  vi.stubGlobal("IntersectionObserver", FakeObserver);
  return {
    setVisible(v: boolean) {
      onScreen = v;
      act(() => {
        observers.forEach((o) => o.report());
      });
    },
  };
}

/** Gives jsdom a matchMedia whose queries match as listed; anything unlisted doesn't match. */
export function stubMatchMedia(matches: Record<string, boolean>): void {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: matches[query] ?? false,
    media: query,
    onchange: null,
    addEventListener: () => {},
    removeEventListener: () => {},
    addListener: () => {},
    removeListener: () => {},
    dispatchEvent: () => false,
  }));
}

/** Shows or hides the tab, as switching browser tabs does. */
export function setTabVisibility(state: "visible" | "hidden"): void {
  vi.spyOn(document, "visibilityState", "get").mockReturnValue(state);
  act(() => {
    document.dispatchEvent(new Event("visibilitychange"));
  });
}
