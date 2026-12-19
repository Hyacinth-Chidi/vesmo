/**
 * The demo's 12-second run (spec: "Timeline"). Times are ms from the start of
 * a run. The devices are drawn from the moment the run is at, so everything
 * that changes on them changes on one of these events.
 */
export const LOOP_MS = 12000;

/** Every moment something changes: a phase starts or the website's cursor moves. */
export const EVENTS: readonly number[] = [0, 150, 900, 1400, 1750, 2400, 2750, 3200, 3600, 3950, 7200, 8150, 9000, 9800, 10800];

/** The moment the code has arrived: the still frame shown when motion is reduced. */
export const STILL_AT = 7200;

export type Phase = "home" | "tapApp" | "countries" | "pick" | "tapBuy" | "number" | "code" | "copy" | "fade";

const PHASES: readonly (readonly [number, Phase])[] = [
  [0, "home"],
  [900, "tapApp"],
  [1400, "countries"],
  [2400, "pick"],
  [3200, "tapBuy"],
  [3600, "number"],
  [7200, "code"],
  [9000, "copy"],
  [10800, "fade"],
];

/** Where the website's cursor is: on the app, the country row, Buy, Copy, or out of the way. */
export type Cursor = "rest" | "app" | "row" | "buy" | "copy";

const CURSOR: readonly (readonly [number, Cursor])[] = [
  [0, "rest"],
  [150, "app"],
  [1750, "row"],
  [2750, "buy"],
  [3950, "rest"],
  [8150, "copy"],
  [9800, "rest"],
];

function lookup<T>(table: readonly (readonly [number, T])[], ms: number): T {
  let value = table[0][1];
  for (const [start, v] of table) if (ms >= start) value = v;
  return value;
}

export function phaseAt(ms: number): Phase {
  return lookup(PHASES, ms);
}

export function cursorAt(ms: number): Cursor {
  return lookup(CURSOR, ms);
}

/** The step lit under the demo: choose (until the number), use it (until the code), read it. */
export function stepAt(ms: number): 0 | 1 | 2 {
  if (ms < 3600) return 0;
  if (ms < 7200) return 1;
  return 2;
}
