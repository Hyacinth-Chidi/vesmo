import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import MoneyChart from "./MoneyChart";
import type { Series } from "@/lib/types";

const day = (d: number) => `2026-12-${String(d).padStart(2, "0")}T00:00:00+01:00`;
const series: Series = {
  bucket: "day",
  points: [1, 2, 3, 4, 5].map((d) => ({
    at: day(d), earnings_usd4: d * 400000, topups_usd4: d * 1000000, spend_usd4: d * 600000,
  })),
};

describe("MoneyChart", () => {
  it("is an image with a summary, a legend and a table of every point", () => {
    const { container } = render(<MoneyChart series={series} />);
    expect(screen.getByRole("img", { name: "Earnings $600.00 and top-ups $1,500.00, by day" })).toBeInTheDocument();
    const legend = screen.getByRole("list", { name: "Legend" });
    expect(within(legend).getByText("Earnings")).toBeInTheDocument();
    expect(within(legend).getByText("Top-ups")).toBeInTheDocument();
    expect(within(legend).queryByText(/Money/)).not.toBeInTheDocument();
    expect(container.querySelectorAll("table tbody tr")).toHaveLength(5);
  });

  it("hides its table inside a clipped box, never on the table itself", () => {
    // Tables ignore the clipping sr-only relies on: an sr-only <table> still made
    // the page taller than its content, so the sidebar slid away at the bottom.
    const { container } = render(<MoneyChart series={series} />);
    const table = container.querySelector("table")!;
    expect(table).not.toHaveClass("sr-only");
    expect(table.parentElement!.tagName).toBe("DIV");
    expect(table.parentElement).toHaveClass("sr-only");
  });

  it("the keyboard moves a tooltip across the points", async () => {
    render(<MoneyChart series={series} />);
    const u = userEvent.setup();
    await u.tab();
    expect(screen.getByRole("group", { name: "Money chart" })).toHaveFocus();
    await u.keyboard("{ArrowRight}{ArrowRight}{ArrowRight}");
    const tip = screen.getByRole("tooltip");
    expect(tip).toHaveTextContent("4 Dec");
    expect(tip).toHaveTextContent("Earnings");
    expect(tip).toHaveTextContent("$160.00");
    expect(tip).toHaveTextContent("Top-ups");
    expect(tip).toHaveTextContent("$400.00");
    expect(tip).toHaveTextContent("5SIM spend");
    expect(tip).toHaveTextContent("$240.00");
    await u.keyboard("{Escape}");
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });

  it("draws a single point without NaN", () => {
    const { container } = render(<MoneyChart series={{ bucket: "hour", points: [series.points[0]] }} />);
    for (const el of container.querySelectorAll("path, circle, line")) {
      for (const attr of ["d", "cx", "cy", "x1", "x2", "y1", "y2"]) expect(el.getAttribute(attr) ?? "").not.toMatch(/NaN|Infinity/);
    }
  });

  it("keeps negative earnings inside the chart", () => {
    const neg: Series = { bucket: "day", points: series.points.map((p, i) => ({ ...p, earnings_usd4: i === 2 ? -900000 : p.earnings_usd4 })) };
    const { container } = render(<MoneyChart series={{ bucket: "hour", points: [neg.points[2]] }} height={200} />);
    for (const c of container.querySelectorAll("circle")) {
      const cy = Number(c.getAttribute("cy"));
      expect(cy).toBeGreaterThanOrEqual(0);
      expect(cy).toBeLessThanOrEqual(200);
    }
  });

  it("says so when no money moved", () => {
    const zero: Series = { bucket: "day", points: series.points.map((p) => ({ ...p, earnings_usd4: 0, topups_usd4: 0, spend_usd4: 0 })) };
    const { container } = render(<MoneyChart series={zero} />);
    expect(screen.getByText("No earnings or top-ups in this period")).toBeInTheDocument();
    expect(container.innerHTML).not.toMatch(/NaN|Infinity/);
  });
});
