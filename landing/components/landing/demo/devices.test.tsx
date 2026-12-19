import { act, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DemoBrowser } from "./DemoBrowser";
import { DemoPhone } from "./DemoPhone";

afterEach(() => {
  vi.useRealTimers();
});

const digits = (root: Element) => root.querySelector(".lp-code-digits .lp-odo")?.getAttribute("data-value");

describe("DemoPhone", () => {
  it("draws the app: home, WhatsApp's countries, the number sheet and the code toast", () => {
    render(<DemoPhone at={0} />);
    for (const text of ["Who needs to text you?", "Pick a country. Cheapest first.", "Buy for V 99", "+44 7700 900412", "Waiting for the code"]) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
    expect(screen.getByText(/^Your code is/)).toHaveTextContent("Your code is 482 913");
    expect(screen.queryByText("vesmo.techfamz.com")).toBeNull();
  });

  it("carries the moment of the run for its styles", () => {
    const { container } = render(<DemoPhone at={7200} />);
    const root = container.firstElementChild;
    expect(root).toHaveClass("lp-on-num", "lp-on-code", "lp-tshow");
    expect(root).toHaveAttribute("data-phase", "code");
  });

  it("rolls the code onto the number's page when it arrives, and back to zeros for the next run", () => {
    const { container, rerender } = render(<DemoPhone at={3600} />);
    expect(digits(container)).toBe("000 000");
    rerender(<DemoPhone at={7200} />);
    expect(digits(container)).toBe("482 913");
    rerender(<DemoPhone at={11400} />);
    expect(digits(container)).toBe("000 000");
  });

  it("counts down while it waits for the code, stops when it arrives, and starts over next run", () => {
    vi.useFakeTimers();
    const { container, rerender } = render(<DemoPhone at={0} />);
    const left = () => container.querySelector(".lp-cd")?.textContent;
    expect(left()).toBe("19:58");
    rerender(<DemoPhone at={3600} />);
    act(() => {
      vi.advanceTimersByTime(3000);
    });
    expect(left()).toBe("19:55");
    rerender(<DemoPhone at={7200} />);
    act(() => {
      vi.advanceTimersByTime(3000);
    });
    expect(left()).toBe("19:55");
    rerender(<DemoPhone at={11400} />);
    expect(left()).toBe("19:58");
  });

  it("the still frame (code arrived) starts no timers", () => {
    vi.useFakeTimers();
    render(<DemoPhone at={7200} />);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("the website on a phone has the address bar and the site's own header", () => {
    render(<DemoPhone at={0} web />);
    expect(screen.getByText("vesmo.techfamz.com")).toBeInTheDocument();
    expect(screen.getByText("No active number")).toBeInTheDocument();
    expect(screen.getByText("Buy a number")).toBeInTheDocument();
    expect(screen.queryByText("Who needs to text you?")).toBeNull();
  });

  it("is decorative: hidden from screen readers", () => {
    const { container } = render(<DemoPhone at={0} />);
    expect(container.firstElementChild).toHaveAttribute("aria-hidden", "true");
  });
});

describe("DemoBrowser", () => {
  it("draws the website: the buy panel, your numbers with the card, and earlier numbers", () => {
    render(<DemoBrowser at={0} />);
    for (const text of ["vesmo.techfamz.com", "Buy a number", "Your numbers", "No active number", "Earlier numbers", "Buy for V 99"]) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
  });

  it("carries the moment of the run, and the card's code rolls in when it arrives", () => {
    const { container, rerender } = render(<DemoBrowser at={3600} />);
    expect(container.firstElementChild).toHaveClass("lp-on-num");
    expect(digits(container)).toBe("000 000");
    rerender(<DemoBrowser at={7200} />);
    expect(container.firstElementChild).toHaveClass("lp-on-code", "lp-tshow");
    expect(digits(container)).toBe("482 913");
  });

  it("is decorative: hidden from screen readers", () => {
    const { container } = render(<DemoBrowser at={0} />);
    expect(container.firstElementChild).toHaveAttribute("aria-hidden", "true");
  });
});
