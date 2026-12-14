import { afterEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import RollingNumber from "./RollingNumber";

const fmt = (n: number) => `N${Math.round(n)}`;
const motion = (reduce: boolean) =>
  vi.stubGlobal("matchMedia", (q: string) => ({ matches: reduce && q.includes("reduce"), media: q, addEventListener() {}, removeEventListener() {} }));

describe("RollingNumber", () => {
  afterEach(() => vi.useRealTimers());

  it("shows the new value at once when motion is reduced", () => {
    motion(true);
    const { rerender } = render(<RollingNumber value={100} format={fmt} />);
    expect(screen.getByText("N100")).toBeInTheDocument();
    rerender(<RollingNumber value={500} format={fmt} />);
    expect(screen.getByText("N500")).toBeInTheDocument();
  });

  it("rolls to the new value over its duration", () => {
    motion(false);
    vi.useFakeTimers({ toFake: ["requestAnimationFrame", "cancelAnimationFrame", "performance"] });
    const { rerender } = render(<RollingNumber value={100} format={fmt} durationMs={600} />);
    expect(screen.getByText("N100")).toBeInTheDocument();
    rerender(<RollingNumber value={500} format={fmt} durationMs={600} />);
    act(() => { vi.advanceTimersByTime(200); });
    const mid = Number(screen.getByText(/^N\d+$/).textContent!.slice(1));
    expect(mid).toBeGreaterThan(100);
    expect(mid).toBeLessThan(500);
    act(() => { vi.advanceTimersByTime(600); });
    expect(screen.getByText("N500")).toBeInTheDocument();
  });
});
