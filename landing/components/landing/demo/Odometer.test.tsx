import { act, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { stubMatchMedia } from "@/test/env";
import { Odometer } from "./Odometer";

const transforms = (root: HTMLElement) => [...root.querySelectorAll<HTMLElement>(".lp-odo-strip")].map((s) => s.style.transform);

afterEach(() => {
  vi.useRealTimers();
});

describe("Odometer", () => {
  it("shows each digit in its own window on the middle strip, with a gap for the space", () => {
    const { container } = render(<Odometer value="482 913" />);
    expect(transforms(container)).toEqual([
      "translateY(-14em)", "translateY(-18em)", "translateY(-12em)", "translateY(-19em)", "translateY(-11em)", "translateY(-13em)",
    ]);
    expect(container.querySelectorAll(".lp-odo-gap")).toHaveLength(1);
    expect(container.querySelector(".lp-odo")).toHaveAttribute("data-value", "482 913");
  });

  it("rolls forward through a full turn to the new digits, then settles back on the middle strip", () => {
    vi.useFakeTimers();
    const { container, rerender } = render(<Odometer value="12" />);
    rerender(<Odometer value="34" />);
    expect(transforms(container)).toEqual(["translateY(-23em)", "translateY(-24em)"]);
    act(() => {
      vi.advanceTimersByTime(2000);
    });
    expect(transforms(container)).toEqual(["translateY(-13em)", "translateY(-14em)"]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("with reduced motion it never rolls: the digits jump and no timer starts", () => {
    stubMatchMedia({ "(prefers-reduced-motion: reduce)": true });
    vi.useFakeTimers();
    const { container, rerender } = render(<Odometer value="12" />);
    rerender(<Odometer value="34" />);
    expect(transforms(container)).toEqual(["translateY(-13em)", "translateY(-14em)"]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("with roll off, jumps straight to the new digits", () => {
    vi.useFakeTimers();
    const { container, rerender } = render(<Odometer value="12" roll={false} />);
    rerender(<Odometer value="00" roll={false} />);
    expect(transforms(container)).toEqual(["translateY(-10em)", "translateY(-10em)"]);
    expect(vi.getTimerCount()).toBe(0);
  });
});
