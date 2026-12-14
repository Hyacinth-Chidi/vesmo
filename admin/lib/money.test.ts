import { describe, expect, it } from "vitest";
import {
  formatBP, formatCredits, formatDate, formatKobo, formatUSD, formatUSD4,
  parseDecimal, parseNairaToKobo, parsePercentToBP, parseUSDToUSD4,
} from "./money";

describe("parseDecimal", () => {
  const ok: [string, number, bigint][] = [
    ["3000", 2, 300000n], ["3,000", 2, 300000n], [" 3000.5 ", 2, 300050n], ["0.01", 2, 1n],
    ["1,234,567.89", 2, 123456789n], ["0", 2, 0n],
  ];
  it.each(ok)("parses %s", (s, d, want) => expect(parseDecimal(s, d)).toBe(want));
  const bad = ["3000.505", "1e3", "-5", "3,00", "", ".5", "5.", "1,2345", "12,34,567", "abc", "+5", "3 000"];
  it.each(bad)("rejects %j", (s) => expect(parseDecimal(s, 2)).toBeNull());
});

describe("unit parsers", () => {
  it("percent to basis points", () => {
    expect(parsePercentToBP("15.5")).toBe(1550);
    expect(parsePercentToBP("101.5")).toBe(10150);
    expect(parsePercentToBP("30.555")).toBeNull();
  });
  it("naira to kobo", () => expect(parseNairaToKobo("3,000")).toBe(300000));
  it("usd to usd4", () => expect(parseUSDToUSD4("1.2")).toBe(12000));
  it("rejects values above the safe integer range", () => expect(parseNairaToKobo("99999999999999999")).toBeNull());
});

describe("formatting", () => {
  it("naira", () => {
    expect(formatKobo(300050)).toBe("₦3,000.50");
    expect(formatKobo(-5000)).toBe("-₦50.00");
    expect(formatKobo(1)).toBe("₦0.01");
  });
  it("usd", () => expect(formatUSD4(12000)).toBe("$1.2000"));
  it("usd to the cent, for balances", () => {
    expect(formatUSD(384000)).toBe("$38.40");
    expect(formatUSD(500000)).toBe("$50.00");
    expect(formatUSD(12345)).toBe("$1.23");
    expect(formatUSD(12350)).toBe("$1.24");
  });
  it("credits", () => {
    expect(formatCredits(1)).toBe("1 credit");
    expect(formatCredits(1234)).toBe("1,234 credits");
    expect(formatCredits(-400)).toBe("-400 credits");
  });
  it("basis points", () => {
    expect(formatBP(1500)).toBe("15%");
    expect(formatBP(1550)).toBe("15.5%");
    expect(formatBP(25)).toBe("0.25%");
  });
  it("dates in Lagos time", () => expect(formatDate("2026-12-09T13:05:00Z")).toBe("9 Dec 2026, 14:05"));
});

describe("toInput", () => {
  it("renders integers as editable decimal text", async () => {
    const { toInput } = await import("./money");
    expect(toInput(150000, 2)).toBe("1500");
    expect(toInput(300050, 2)).toBe("3000.5");
    expect(toInput(1550, 2)).toBe("15.5");
    expect(toInput(50000, 4)).toBe("5");
    expect(toInput(12345, 4)).toBe("1.2345");
  });
});
