import { act, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubIntersection, stubMatchMedia } from "@/test/env";
import { Stage } from "./Stage";

const advance = (ms: number) =>
  act(() => {
    vi.advanceTimersByTime(ms);
  });
const view = () => document.getElementById("how")?.getAttribute("data-view");
const phone = () => document.querySelector(".lp-st-phone .lp-pd");
const browser = () => document.querySelector(".lp-st-browser .lp-bd");
const steps = () => [...document.querySelectorAll(".lp-stp")].map((li) => li.className.replace("lp-stp", "").trim());
/** jsdom's own matchMedia treats its 1024px window as a computer, so every test says which screen it is on. */
const phoneScreen = () => stubMatchMedia({});
const pick = (name: string) =>
  act(() => {
    screen.getByRole("button", { name }).click();
  });

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

describe("Stage", () => {
  it("keeps the keyword heading and the three steps, in order", () => {
    phoneScreen();
    render(<Stage />);
    expect(screen.getByRole("heading", { level: 2 })).toHaveTextContent("How to receive SMS online");
    expect(screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual([
      "Choose the app and a country",
      "Use your virtual number",
      "Read the SMS code here",
    ]);
  });

  it("the switch is a labelled pair of buttons", () => {
    phoneScreen();
    render(<Stage />);
    const group = screen.getByRole("group", { name: "Show the demo for" });
    expect(within(group).getAllByRole("button").map((b) => b.textContent)).toEqual(["Mobile app", "Website"]);
  });

  it("computers start on the website, since the hero already plays the app", () => {
    stubMatchMedia({ "(min-width: 900px)": true });
    render(<Stage />);
    expect(view()).toBe("web");
    expect(screen.getByRole("button", { name: "Website" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("button", { name: "Mobile app" })).toHaveAttribute("aria-pressed", "false");
  });

  it("phones start on the mobile app", () => {
    phoneScreen();
    render(<Stage />);
    expect(view()).toBe("app");
    expect(screen.getByRole("button", { name: "Mobile app" })).toHaveAttribute("aria-pressed", "true");
  });

  it("flips after each run, until someone picks a view", () => {
    phoneScreen();
    stubIntersection(true);
    render(<Stage />);
    advance(12000);
    expect(view()).toBe("web");
    advance(12000);
    expect(view()).toBe("app");
    pick("Website");
    expect(view()).toBe("web");
    advance(24000);
    expect(view()).toBe("web");
  });

  it("picking a view starts its run from home", () => {
    phoneScreen();
    stubIntersection(true);
    render(<Stage />);
    advance(4000);
    expect(phone()).toHaveClass("lp-on-num");
    pick("Mobile app");
    expect(phone()).not.toHaveClass("lp-on-ctry");
    expect(steps()).toEqual(["lp-on", "", ""]);
  });

  it("only the chosen device plays; the other rests on home", () => {
    phoneScreen();
    stubIntersection(true);
    render(<Stage />);
    advance(3600);
    expect(phone()).toHaveClass("lp-on-num");
    expect(browser()).not.toHaveClass("lp-on-ctry");
  });

  it("the steps light up with the run, and clear while it fades", () => {
    phoneScreen();
    stubIntersection(true);
    render(<Stage />);
    expect(steps()).toEqual(["lp-on", "", ""]);
    advance(3600);
    expect(steps()).toEqual(["lp-done", "lp-on", ""]);
    advance(3600);
    expect(steps()).toEqual(["lp-done", "lp-done", "lp-on"]);
    advance(3600); // 10,800 ms: the finished run fades out
    expect(steps()).toEqual(["", "", ""]);
  });

  it("the steps rest while the demo is off screen, so the first bar starts fresh when it comes back", () => {
    phoneScreen();
    const io = stubIntersection(true);
    render(<Stage />);
    advance(4000);
    expect(steps()).toEqual(["lp-done", "lp-on", ""]);
    io.setVisible(false);
    expect(steps()).toEqual(["", "", ""]);
    io.setVisible(true);
    expect(steps()).toEqual(["lp-on", "", ""]);
  });

  it("reduced motion: the code moment with every step lit, no timers, and the switch still works", () => {
    stubIntersection(true);
    stubMatchMedia({ "(prefers-reduced-motion: reduce)": true });
    render(<Stage />);
    expect(phone()).toHaveClass("lp-on-code");
    expect(steps()).toEqual(["lp-done", "lp-done", "lp-done"]);
    expect(vi.getTimerCount()).toBe(0);
    pick("Website");
    expect(view()).toBe("web");
    expect(browser()).toHaveClass("lp-on-code");
    expect(vi.getTimerCount()).toBe(0);
  });
});
