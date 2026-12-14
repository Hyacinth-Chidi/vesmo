import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import MoneyChart from "./MoneyChart";
import type { Series } from "@/lib/types";

const day = (d: number) => `2026-12-${String(d).padStart(2, "0")}T00:00:00+01:00`;
const series: Series = {
  bucket: "day",
  points: [1, 2, 3, 4, 5].map((d) => ({
    at: day(d), cash_in_kobo: d * 1000000, cash_out_kobo: d * 600000, est_profit_kobo: d * 400000,
  })),
};

describe("MoneyChart", () => {
  it("is an image with a summary, a legend and a table of every point", () => {
    const { container } = render(<MoneyChart series={series} />);
    expect(screen.getByRole("img", { name: /Money in ₦150,000 and money out ₦90,000/ })).toBeInTheDocument();
    const legend = screen.getByRole("list", { name: "Legend" });
    expect(within(legend).getByText("Money in")).toBeInTheDocument();
    expect(within(legend).getByText("Money out")).toBeInTheDocument();
    expect(container.querySelectorAll("table tbody tr")).toHaveLength(5);
  });

  it("the keyboard moves a tooltip across the points", async () => {
    render(<MoneyChart series={series} />);
    const u = userEvent.setup();
    await u.tab();
    expect(screen.getByRole("group", { name: "Money chart" })).toHaveFocus();
    await u.keyboard("{ArrowRight}{ArrowRight}{ArrowRight}");
    const tip = screen.getByRole("tooltip");
    expect(tip).toHaveTextContent("4 Dec");
    expect(tip).toHaveTextContent("₦40,000.00");
    expect(tip).toHaveTextContent("₦24,000.00");
    expect(tip).toHaveTextContent("₦16,000.00");
    await u.keyboard("{Escape}");
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });

  it("draws a single point without NaN", () => {
    const { container } = render(<MoneyChart series={{ bucket: "hour", points: [series.points[0]] }} />);
    for (const el of container.querySelectorAll("path, circle, line")) {
      for (const attr of ["d", "cx", "cy", "x1", "x2", "y1", "y2"]) expect(el.getAttribute(attr) ?? "").not.toMatch(/NaN|Infinity/);
    }
  });

  it("says so when no money moved", () => {
    const zero: Series = { bucket: "day", points: series.points.map((p) => ({ ...p, cash_in_kobo: 0, cash_out_kobo: 0, est_profit_kobo: 0 })) };
    const { container } = render(<MoneyChart series={zero} />);
    expect(screen.getByText("No money in during this period")).toBeInTheDocument();
    expect(container.innerHTML).not.toMatch(/NaN|Infinity/);
  });
});
