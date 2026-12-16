import { describe, expect, it } from "vitest";
import { bucketLabel, earningsChange, formatChange, resample } from "./series";
import { formatKoboWhole } from "./money";

const totals = (earnings_usd4: number) => ({ earnings_usd4, topups_usd4: 0, spend_usd4: 0 });

describe("earningsChange", () => {
  it("is the change against the previous period", () => {
    expect(earningsChange(12190000, totals(10296500))).toBeCloseTo(0.1839, 4);
    expect(earningsChange(50, totals(100))).toBe(-0.5);
    expect(earningsChange(50, totals(-100))).toBe(1.5);
  });

  it("is null when there is nothing to compare with", () => {
    expect(earningsChange(500, totals(0))).toBeNull();
    expect(earningsChange(500, null)).toBeNull();
  });
});

describe("formatChange", () => {
  it("signs and rounds to one decimal", () => {
    expect(formatChange(0.18389)).toBe("+18.4%");
    expect(formatChange(-0.032)).toBe("−3.2%");
    expect(formatChange(0)).toBe("0.0%");
  });
});

describe("resample", () => {
  it("stretches or squeezes a series linearly", () => {
    expect(resample([0, 10], 3)).toEqual([0, 5, 10]);
    expect(resample([0, 10, 20, 30], 2)).toEqual([0, 30]);
  });

  it("handles empty and single-point series", () => {
    expect(resample([], 4)).toEqual([0, 0, 0, 0]);
    expect(resample([7], 1)).toEqual([7]);
    expect(resample([7], 3)).toEqual([7, 7, 7]);
    expect(resample([1, 2, 3], 1)).toEqual([3]);
  });
});

describe("bucketLabel", () => {
  it("labels each bucket size in Lagos time", () => {
    expect(bucketLabel("2026-12-14T09:00:00+01:00", "hour")).toBe("09:00");
    expect(bucketLabel("2026-12-07T00:00:00+01:00", "day")).toBe("7 Dec");
    expect(bucketLabel("2026-11-30T23:00:00Z", "day")).toBe("1 Dec");
    expect(bucketLabel("2026-12-01T00:00:00+01:00", "week")).toBe("w/c 1 Dec");
    expect(bucketLabel("2026-12-01T00:00:00+01:00", "month")).toBe("Dec 2026");
  });
});

describe("formatKoboWhole", () => {
  it("shows whole naira for headline figures", () => {
    expect(formatKoboWhole(12190000)).toBe("₦121,900");
    expect(formatKoboWhole(12190050)).toBe("₦121,901");
    expect(formatKoboWhole(-250000)).toBe("-₦2,500");
    expect(formatKoboWhole(0)).toBe("₦0");
  });
});
