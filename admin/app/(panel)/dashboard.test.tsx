import { describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import Dashboard from "./page";
import { mockFetch } from "@/test/mockFetch";
import { navState } from "@/test/nav";
import { setSession } from "@/lib/session";
import { queryClient } from "@/lib/queryClient";
import type { Dashboard as D, Series } from "@/lib/types";

const series = (n = 30, scale = 1): Series => ({
  bucket: "day",
  points: Array.from({ length: n }, (_, i) => ({
    at: new Date(Date.UTC(2026, 10, 15 + i) - 3600_000).toISOString(),
    cash_in_kobo: (1000000 + i * 20000) * scale, cash_out_kobo: (600000 + i * 12000) * scale, est_profit_kobo: (400000 + i * 8000) * scale,
  })),
});

const base: D = {
  fivesim_balance_usd4: 384000, cash_in_kobo: 48620000, cash_out_kobo: 31245000, est_profit_kobo: 12190000,
  top_services: [
    { product: "whatsapp", orders: 214, est_profit_kobo: 4830000 },
    { product: "telegram", orders: 132, est_profit_kobo: 2910000 },
  ],
  credits_held: 18450, negative_accounts: 0, active_orders: 7, success_rate_bp: 9240, review_queue: 2, open_reconcile: 1,
  open_alerts: [{ id: 1, key: "fivesim-balance", message: "5SIM balance is low", count: 2, first_at: "2026-12-09T09:00:00Z", last_at: "2026-12-09T09:42:00Z", resolved_at: null }],
  series: series(),
  previous: { cash_in_kobo: 40000000, cash_out_kobo: 26000000, est_profit_kobo: 10296500 },
};

function setup(d: Partial<D> = {}, lowBalance = 500000) {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  return mockFetch({
    "GET /admin/v1/dashboard": { body: { ...base, ...d } },
    "GET /admin/v1/settings": { body: { low_balance_usd4: lowBalance } },
  });
}

const stat = (label: string) => screen.getByText(label).closest("[data-tile]") as HTMLElement;
const attention = () => screen.queryByRole("region", { name: "Needs your attention" });

describe("dashboard", () => {
  it("leads with profit and its change, then money in and out", async () => {
    setup();
    render(<Dashboard />);
    expect(await screen.findByText("₦121,900")).toBeInTheDocument();
    expect(screen.getByText("Profit, last 30 days")).toBeInTheDocument();
    expect(screen.getByText(/\+18\.4%/)).toHaveTextContent("+18.4% vs the 30 days before");
    expect(screen.getByText("₦486,200")).toBeInTheDocument();
    expect(screen.getByText("₦312,450")).toBeInTheDocument();
    expect(screen.getByRole("img", { name: /^Money in .* and money out/ })).toBeInTheDocument();
  });

  it("shows the business numbers in the strip", async () => {
    setup();
    render(<Dashboard />);
    await screen.findByText("₦121,900");
    expect(within(stat("5SIM balance")).getByText("$38.4000")).toBeInTheDocument();
    expect(within(stat("Credits customers hold")).getByText("18,450")).toBeInTheDocument();
    expect(within(stat("Credits customers hold")).getByRole("img", { name: "vCredits" })).toBeInTheDocument();
    expect(within(stat("Active orders")).getByText("7")).toBeInTheDocument();
    expect(within(stat("Success rate")).getByText("92.4%")).toBeInTheDocument();
  });

  it("lists best services and what needs attention", async () => {
    setup();
    render(<Dashboard />);
    await screen.findByText("₦121,900");
    const best = screen.getByRole("region", { name: "Best services" });
    expect(within(best).getByText("whatsapp")).toBeInTheDocument();
    expect(within(best).getByText("214")).toBeInTheDocument();
    expect(within(best).getByText("₦48,300.00")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Orders to review/ })).toHaveAttribute("href", "/orders?review=1");
  });

  it("the attention line links to what needs you, and hides when nothing does", async () => {
    setup({ fivesim_balance_usd4: 40000 });
    const { unmount } = render(<Dashboard />);
    await screen.findByText("₦121,900");
    await waitFor(() => expect(attention()).not.toBeNull());
    const line = attention()!;
    expect(within(line).getByRole("link", { name: "5SIM balance is low" })).toBeInTheDocument();
    expect(within(line).getByRole("link", { name: "2 orders to review" })).toHaveAttribute("href", "/orders?review=1");
    expect(within(line).getByRole("link", { name: "1 thing to check" })).toHaveAttribute("href", "/review");
    expect(within(line).getByRole("link", { name: "1 open alert" })).toHaveAttribute("href", "/review");
    unmount();
    queryClient.clear(); // a later visit, with a fresh answer
    setup({ review_queue: 0, open_reconcile: 0, open_alerts: [] }, 300000); // $38.40 is above a $30 alert
    render(<Dashboard />);
    await screen.findByText("₦121,900");
    await waitFor(() => expect(screen.getByText("$38.4000")).toBeInTheDocument());
    expect(attention()).toBeNull();
  });

  it("dashboardShowsFiveSimError without calling the balance low", async () => {
    setup({ fivesim_balance_usd4: null, fivesim_error: "fivesim: unauthorized", review_queue: 0, open_reconcile: 0, open_alerts: [] });
    render(<Dashboard />);
    expect(await within(await waitFor(() => stat("5SIM balance"))).findByText("Unavailable")).toBeInTheDocument();
    expect(screen.getByText("fivesim: unauthorized")).toBeInTheDocument();
    expect(attention()).toBeNull();
  });

  it("dashboardLowBalanceWarning", async () => {
    setup({ fivesim_balance_usd4: 40000 });
    render(<Dashboard />);
    await screen.findByText("$4.0000");
    await waitFor(() => expect(stat("5SIM balance")).toHaveAttribute("data-tone", "amber"));
    expect(within(stat("5SIM balance")).getByText(/top up/i)).toBeInTheDocument();
  });

  it("negative accounts are shown in red", async () => {
    setup({ negative_accounts: 2 });
    render(<Dashboard />);
    expect(await screen.findByText("2 accounts below zero")).toHaveAttribute("data-tone", "red");
  });

  it("dashboardPeriodSwitch", async () => {
    const m = setup();
    render(<Dashboard />);
    await screen.findByText("₦121,900");
    expect(m.last("GET /admin/v1/dashboard")!.query.get("period")).toBe("30d");
    await userEvent.setup().click(screen.getByRole("button", { name: "7 days" }));
    expect(navState.replace).toHaveBeenCalledWith("/?period=7d");
  });

  it("reads the period from the URL", async () => {
    navState.search = "period=today";
    const m = setup();
    render(<Dashboard />);
    await screen.findByText("₦121,900");
    expect(m.last("GET /admin/v1/dashboard")!.query.get("period")).toBe("today");
    expect(screen.getByRole("button", { name: "Today" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByText("Profit, today")).toBeInTheDocument();
  });

  it("keeps the old figures on screen while another period loads", async () => {
    setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    mockFetch({
      "GET /admin/v1/dashboard": ({ query }) => (query.get("period") === "7d"
        ? gate.then(() => ({ body: { ...base, est_profit_kobo: 3000000 } })) : { body: base }),
      "GET /admin/v1/settings": { body: { low_balance_usd4: 500000 } },
    });
    const { rerender } = render(<Dashboard />);
    await screen.findByText("₦121,900");
    navState.search = "period=7d";
    rerender(<Dashboard />);
    expect(screen.getByText("₦121,900")).toBeInTheDocument();
    expect(screen.queryByRole("status", { name: "Loading" })).not.toBeInTheDocument();
    release();
    expect(await screen.findByText("₦30,000")).toBeInTheDocument();
  });

  it("shows a skeleton on first load", () => {
    setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    mockFetch({ "GET /admin/v1/dashboard": () => new Promise(() => {}), "GET /admin/v1/settings": { body: {} } });
    render(<Dashboard />);
    expect(screen.getByRole("status", { name: "Loading" })).toBeInTheDocument();
  });

  it("all time has no change figure", async () => {
    navState.search = "period=all";
    setup({ previous: null });
    render(<Dashboard />);
    await screen.findByText("₦121,900");
    expect(screen.queryByText(/vs the/)).not.toBeInTheDocument();
  });

  it("a brand-new install reads calmly: zeros, a flat chart, no change figure", async () => {
    setup({
      cash_in_kobo: 0, cash_out_kobo: 0, est_profit_kobo: 0, top_services: [], review_queue: 0, open_reconcile: 0, open_alerts: [],
      series: series(30, 0), previous: { cash_in_kobo: 0, cash_out_kobo: 0, est_profit_kobo: 0 },
    });
    const { container } = render(<Dashboard />);
    expect(await screen.findByText("No money in during this period")).toBeInTheDocument();
    expect(screen.queryByText(/vs the/)).not.toBeInTheDocument();
    expect(container.innerHTML).not.toMatch(/NaN|Infinity/);
  });
});
