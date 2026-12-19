import { act, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubIntersection, stubMatchMedia } from "@/test/env";
import { RollingCode } from "./RollingCode";

const advance = (ms: number) =>
  act(() => {
    vi.advanceTimersByTime(ms);
  });
const caption = () => document.querySelector(".lp-rc-cap")?.textContent;
const code = () => document.querySelector(".lp-odo")?.getAttribute("data-value");

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

describe("RollingCode", () => {
  it("shows WhatsApp's code first, then Telegram's, and comes back round after Instagram", () => {
    stubIntersection(true);
    render(<RollingCode />);
    expect(caption()).toBe("WhatsApp code for +44 7700 900412");
    expect(code()).toBe("482 913");
    advance(3399);
    expect(caption()).toBe("WhatsApp code for +44 7700 900412");
    advance(1);
    expect(caption()).toBe("Telegram code for +1 202 555 0143");
    expect(code()).toBe("552 108");
    advance(3400 * 3);
    expect(caption()).toBe("Instagram code for +1 438 555 0119");
    advance(3400);
    expect(caption()).toBe("WhatsApp code for +44 7700 900412");
  });

  it("waits while it is off screen", () => {
    stubIntersection(false);
    render(<RollingCode />);
    advance(3400 * 2);
    expect(caption()).toBe("WhatsApp code for +44 7700 900412");
  });

  it("reduced motion: one still code and no timers", () => {
    stubIntersection(true);
    stubMatchMedia({ "(prefers-reduced-motion: reduce)": true });
    render(<RollingCode />);
    advance(3400 * 3);
    expect(caption()).toBe("WhatsApp code for +44 7700 900412");
    expect(vi.getTimerCount()).toBe(0);
  });

  it("is decorative: hidden from screen readers", () => {
    stubIntersection(true);
    const { container } = render(<RollingCode />);
    expect(container.firstElementChild).toHaveAttribute("aria-hidden", "true");
  });
});
