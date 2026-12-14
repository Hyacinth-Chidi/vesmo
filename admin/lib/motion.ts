/** True when the device asks for less motion (or the browser can't say). */
export function prefersReducedMotion(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") return true;
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

/** Ease-out cubic: fast start, gentle settle. */
export const easeOut = (t: number) => 1 - (1 - t) ** 3;
