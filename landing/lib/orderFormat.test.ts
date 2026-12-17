import { describe, expect, it } from "vitest";
import { formatPhone } from "./orderFormat";

describe("formatPhone", () => {
  it("spaces numbers the way the app does", () => {
    expect(formatPhone("+447700900461")).toBe("+44 7700 900461");
    expect(formatPhone("+15550001234")).toBe("+1 555 000 1234");
    expect(formatPhone("+2348031234567")).toBe("+234 8031 234567");
    expect(formatPhone("+79161234567")).toBe("+7 916 123 4567");
  });

  it("leaves short or odd values alone", () => {
    expect(formatPhone("12345")).toBe("12345");
    expect(formatPhone("")).toBe("");
  });

  it("adds the plus when the API leaves it off", () => {
    expect(formatPhone("447700900461")).toBe("+44 7700 900461");
  });
});
