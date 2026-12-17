import { beforeEach, describe, expect, it, vi } from "vitest";
import { PRICE_COUNTRIES, priceCountry, setPriceCountry } from "@/lib/priceCountry";

function inZone(timeZone: string) {
  vi.spyOn(Intl.DateTimeFormat.prototype, "resolvedOptions").mockReturnValue({
    ...new Intl.DateTimeFormat().resolvedOptions(),
    timeZone,
  });
}

beforeEach(() => localStorage.clear());

describe("priceCountry", () => {
  it("lists Korapay's countries and US dollars for everyone else", () => {
    expect(PRICE_COUNTRIES.map((c) => c.code)).toEqual(["NG", "KE", "GH", "ZA", "CI", "CM", "EG", "TZ", "ZZ"]);
    expect(PRICE_COUNTRIES.at(-1)).toEqual({ code: "ZZ", name: "Other (US dollars)" });
  });

  it("uses the saved country for prices", () => {
    inZone("Africa/Lagos");
    setPriceCountry("KE");
    expect(localStorage.getItem("vesmo.priceCountry")).toBe("KE");
    expect(priceCountry()).toBe("KE");
  });

  it("falls back to the time zone when nothing is saved", () => {
    inZone("Africa/Accra");
    expect(priceCountry()).toBe("GH");
    inZone("Europe/Berlin");
    expect(priceCountry()).toBe("ZZ");
  });

  it("ignores a saved value it doesn't know, and never saves one", () => {
    inZone("Africa/Nairobi");
    localStorage.setItem("vesmo.priceCountry", "FR");
    expect(priceCountry()).toBe("KE");
    localStorage.clear();
    setPriceCountry("FR");
    expect(localStorage.getItem("vesmo.priceCountry")).toBeNull();
    setPriceCountry("GH");
    expect(priceCountry()).toBe("GH");
  });
});
