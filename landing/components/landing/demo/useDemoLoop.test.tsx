import { act, render, screen } from "@testing-library/react";
import { useRef } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { setTabVisibility, stubIntersection, stubMatchMedia } from "@/test/env";
import { useDemoLoop } from "./useDemoLoop";

function Probe() {
  const ref = useRef<HTMLDivElement>(null);
  const { at, cycle, still, playing, restart } = useDemoLoop(ref);
  return (
    <div ref={ref} data-testid="probe" data-at={at} data-cycle={cycle} data-still={String(still)} data-playing={String(playing)}>
      <button type="button" onClick={restart}>
        Again
      </button>
    </div>
  );
}

const probe = () => screen.getByTestId("probe");
const advance = (ms: number) =>
  act(() => {
    vi.advanceTimersByTime(ms);
  });

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

describe("useDemoLoop", () => {
  it("advances through the events while on screen, and counts each run", () => {
    stubIntersection(true);
    render(<Probe />);
    expect(probe()).toHaveAttribute("data-at", "0");
    advance(1400);
    expect(probe()).toHaveAttribute("data-at", "1400");
    advance(5000); // 6400 ms in: the number is up, the cursor moved away at 3950
    expect(probe()).toHaveAttribute("data-at", "3950");
    expect(probe()).toHaveAttribute("data-cycle", "0");
    advance(5600); // 12,000 ms: the second run starts
    expect(probe()).toHaveAttribute("data-at", "0");
    expect(probe()).toHaveAttribute("data-cycle", "1");
  });

  it("says it is playing only while on screen with the tab visible", () => {
    const io = stubIntersection(true);
    render(<Probe />);
    expect(probe()).toHaveAttribute("data-playing", "true");
    io.setVisible(false);
    expect(probe()).toHaveAttribute("data-playing", "false");
    io.setVisible(true);
    setTabVisibility("hidden");
    expect(probe()).toHaveAttribute("data-playing", "false");
  });

  it("never says it is playing with reduced motion", () => {
    stubIntersection(true);
    stubMatchMedia({ "(prefers-reduced-motion: reduce)": true });
    render(<Probe />);
    expect(probe()).toHaveAttribute("data-playing", "false");
  });

  it("stands still off screen", () => {
    const io = stubIntersection(false);
    render(<Probe />);
    advance(5000);
    expect(probe()).toHaveAttribute("data-at", "0");
    io.setVisible(true);
    advance(900);
    expect(probe()).toHaveAttribute("data-at", "900");
  });

  it("starts again from home when it comes back on screen", () => {
    const io = stubIntersection(true);
    render(<Probe />);
    advance(4000);
    expect(probe()).toHaveAttribute("data-at", "3950");
    io.setVisible(false);
    expect(probe()).toHaveAttribute("data-at", "0");
    advance(5000);
    expect(probe()).toHaveAttribute("data-at", "0");
    io.setVisible(true);
    advance(150);
    expect(probe()).toHaveAttribute("data-at", "150");
  });

  it("stands still while the tab is hidden", () => {
    stubIntersection(true);
    render(<Probe />);
    setTabVisibility("hidden");
    advance(5000);
    expect(probe()).toHaveAttribute("data-at", "0");
    setTabVisibility("visible");
    advance(900);
    expect(probe()).toHaveAttribute("data-at", "900");
  });

  it("reduced motion shows the code moment and starts no timer", () => {
    stubIntersection(true);
    stubMatchMedia({ "(prefers-reduced-motion: reduce)": true });
    render(<Probe />);
    expect(probe()).toHaveAttribute("data-at", "7200");
    expect(probe()).toHaveAttribute("data-still", "true");
    expect(vi.getTimerCount()).toBe(0);
  });

  it("without IntersectionObserver it shows the code moment, still, and starts no timer", () => {
    // jsdom has no IntersectionObserver, as some old browsers don't.
    render(<Probe />);
    expect(probe()).toHaveAttribute("data-at", "7200");
    expect(probe()).toHaveAttribute("data-still", "true");
    expect(vi.getTimerCount()).toBe(0);
  });

  it("restart() starts the run again from home", () => {
    stubIntersection(true);
    render(<Probe />);
    advance(12000 + 4000);
    expect(probe()).toHaveAttribute("data-cycle", "1");
    act(() => screen.getByRole("button", { name: "Again" }).click());
    expect(probe()).toHaveAttribute("data-at", "0");
    expect(probe()).toHaveAttribute("data-cycle", "0");
    advance(900);
    expect(probe()).toHaveAttribute("data-at", "900");
  });

  it("unmounting clears its timers", () => {
    stubIntersection(true);
    const view = render(<Probe />);
    advance(1000);
    expect(vi.getTimerCount()).toBe(1);
    view.unmount();
    expect(vi.getTimerCount()).toBe(0);
  });
});
