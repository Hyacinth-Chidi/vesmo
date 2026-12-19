import { describe, expect, it } from "vitest";
import { EVENTS, LOOP_MS, cursorAt, deviceClass, phaseAt, stepAt } from "./timeline";

describe("the demo's timeline", () => {
  it("names the phase at each moment of the 12-second run", () => {
    expect([0, 899, 900, 1399, 1400, 2399, 2400, 3200, 3600, 7199, 7200, 8999, 9000, 10800, 11399, 11400, 11999].map(phaseAt)).toEqual([
      "home", "home", "tapApp", "tapApp", "countries", "countries", "pick", "tapBuy", "number", "number", "code", "code", "copy", "fade", "fade", "reset", "reset",
    ]);
  });

  it("moves the cursor to the app, the row, Buy, out of the way, Copy, and out of the way again", () => {
    expect([0, 149, 150, 1750, 2750, 3000, 3950, 8150, 9800, 11999].map(cursorAt)).toEqual([
      "rest", "rest", "app", "row", "buy", "buy", "rest", "copy", "rest", "rest",
    ]);
  });

  it("lights the steps: choose until the number, use it until the code, then read it", () => {
    expect([0, 3599, 3600, 7199, 7200, 11999].map(stepAt)).toEqual([0, 0, 1, 1, 2, 2]);
  });

  it("gives each moment the device classes: how far the run has got, and which toast shows", () => {
    expect(deviceClass(0)).toBe("");
    expect(deviceClass(900)).toBe("");
    expect(deviceClass(1400)).toBe("lp-on-ctry");
    expect(deviceClass(2400)).toBe("lp-on-ctry lp-on-pick");
    expect(deviceClass(3600)).toBe("lp-on-ctry lp-on-pick lp-on-num");
    expect(deviceClass(7200)).toBe("lp-on-ctry lp-on-pick lp-on-num lp-on-code lp-tshow");
    expect(deviceClass(9000)).toBe("lp-on-ctry lp-on-pick lp-on-num lp-on-code lp-on-copy lp-tshow lp-tcopy");
    expect(deviceClass(10800)).toBe("lp-on-ctry lp-on-pick lp-on-num lp-on-code lp-on-copy lp-fade lp-tcopy");
    // Out of sight, the devices go back to home so the next run fades in on it.
    expect(deviceClass(11400)).toBe("lp-fade");
  });

  it("the phase and the cursor only change on an event, so a run that wakes on events misses nothing", () => {
    const startOf = (ms: number) => EVENTS.filter((e) => e <= ms).at(-1) ?? 0;
    for (let ms = 0; ms < LOOP_MS; ms += 50) {
      expect(phaseAt(ms)).toBe(phaseAt(startOf(ms)));
      expect(cursorAt(ms)).toBe(cursorAt(startOf(ms)));
      expect(stepAt(ms)).toBe(stepAt(startOf(ms)));
    }
  });
});
