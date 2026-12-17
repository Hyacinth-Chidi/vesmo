import { describe, expect, it } from "vitest";
import { countryFromTimeZone, creditEquivalent, formatMinor } from "./currency";

describe("countryFromTimeZone", () => {
  it("knows the countries Korapay collects in, and nothing else", () => {
    expect(countryFromTimeZone("Africa/Lagos")).toBe("NG");
    expect(countryFromTimeZone("Africa/Nairobi")).toBe("KE");
    expect(countryFromTimeZone("Africa/Accra")).toBe("GH");
    expect(countryFromTimeZone("Africa/Johannesburg")).toBe("ZA");
    expect(countryFromTimeZone("Africa/Abidjan")).toBe("CI");
    expect(countryFromTimeZone("Africa/Douala")).toBe("CM");
    expect(countryFromTimeZone("Africa/Cairo")).toBe("EG");
    expect(countryFromTimeZone("Africa/Dar_es_Salaam")).toBe("TZ");
    expect(countryFromTimeZone("Europe/Paris")).toBe("ZZ");
    expect(countryFromTimeZone("")).toBe("ZZ");
  });
});

describe("formatMinor", () => {
  it("drops a zero fraction and spaces letter symbols", () => {
    expect(formatMinor(300000, { symbol: "₦", digits: 2 })).toBe("₦3,000");
    expect(formatMinor(300050, { symbol: "₦", digits: 2 })).toBe("₦3,000.50");
    expect(formatMinor(68000, { symbol: "KSh", digits: 2 })).toBe("KSh 680");
    expect(formatMinor(499, { symbol: "$", digits: 2 })).toBe("$4.99");
    expect(formatMinor(3150, { symbol: "CFA", digits: 0 })).toBe("CFA 3,150");
  });
});

describe("creditEquivalent", () => {
  const naira = { currency: { code: "NGN", symbol: "₦", digits: 2 }, packs: [
    { id: 2, name: "Big", credits: 1000, badge: "", price_minor: 100000 },
    { id: 1, name: "Starter", credits: 150, badge: "", price_minor: 20000 },
  ] };
  const dollars = { currency: { code: "USD", symbol: "$", digits: 2 }, packs: [{ id: 1, name: "Starter", credits: 150, badge: "", price_minor: 130 }] };
  const cfa = { currency: { code: "XOF", symbol: "CFA", digits: 0 }, packs: [{ id: 1, name: "Starter", credits: 150, badge: "", price_minor: 500 }] };

  it("prices vCredits at the smallest pack's rate, in whole units from ten up", () => {
    const eq = creditEquivalent(naira)!;
    expect(eq(11)).toBe("≈ ₦15"); // 11 × ₦200 / 150 = ₦14.67
    expect(eq(99)).toBe("≈ ₦132");
    expect(eq(3)).toBe("≈ ₦4"); // ₦4.00 exactly
    expect(eq(2)).toBe("≈ ₦2.67");
  });

  it("keeps cents below ten, and says less than a cent when it rounds to nothing", () => {
    const eq = creditEquivalent(dollars)!;
    expect(eq(11)).toBe("≈ $0.10"); // 9.53 cents
    expect(eq(1250)).toBe("≈ $11"); // $10.83
    expect(eq(700)).toBe("≈ $6.07");
    expect(eq(0)).toBe("< $0.01");
  });

  it("works for currencies without decimals", () => {
    expect(creditEquivalent(cfa)!(11)).toBe("≈ CFA 37");
  });

  it("has nothing to say without packs or a currency", () => {
    expect(creditEquivalent(null)).toBeNull();
    expect(creditEquivalent({ currency: null, packs: [] })).toBeNull();
    expect(creditEquivalent({ currency: naira.currency, packs: [] })).toBeNull();
  });
});
