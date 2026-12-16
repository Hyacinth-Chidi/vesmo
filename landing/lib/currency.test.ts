import { describe, expect, it } from "vitest";
import { countryFromTimeZone, formatMinor } from "./currency";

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
