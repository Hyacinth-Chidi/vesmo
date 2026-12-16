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
    earnings_usd4: (400000 + i * 8000) * scale, topups_usd4: (1000000 + i * 20000) * scale, spend_usd4: (600000 + i * 12000) * scale,
  })),
});

const base: D = {
  fivesim_balance_usd4: 384000, earnings_usd4: 12_405_000, topups_usd4: 32_413_300, spend_usd4: 20_830_000,
  top_services: [
    { product: "whatsapp", orders: 214, earnings_usd4: 4_830_000 },
    { product: "telegram", orders: 132, earnings_usd4: 2_910_000 },
  ],
  credits_held: 18450, balances_usd4: 1_230_000, ngn_rate_e4: 1_500_000_000, negative_accounts: 0, active_orders: 7, success_rate_bp: 9240, review_queue: 2, open_reconcile: 1,
  open_alerts: [{ id: 1, key: "fivesim-balance", message: "5SIM balance is low", count: 2, first_at: "2026-12-09T09:00:00Z", last_at: "2026-12-09T09:42:00Z", resolved_at: null }],
  series: series(),
  previous: { earnings_usd4: 10_478_000, topups_usd4: 26_666_700, spend_usd4: 17_333_300 },
};

function setup(d: Partial<D> = {}, lowBalance = 500000) {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  return mockFetch({
    "GET /admin/v1/dashboard": { body: { ...base, ...d } },
    "GET /admin/v1/settings": { body: { low_balance_usd4: lowBalance } },
  });
}

const stat = (label: string) => screen.getByText(label).closest("[data-tile]") as HTMLElement;
const figure = (label: string) => screen.getAllByText(label).map((e) => e.closest("[data-figure]")).find(Boolean) as HTMLElement;
const attention = () => screen.queryByRole("region", { name: "Needs your attention" });

describe("dashboard", () => {
  it("leads with earnings in dollars, the naira beneath and the change", async () => {
    setup();
    render(<Dashboard />);
    const head = await screen.findByRole("region", { name: "Earnings" });
    expect(within(head).getByText("$1,240.50")).toBeInTheDocument();
    expect(within(head).getByText("Earnings, last 30 days")).toBeInTheDocument();
    expect(within(head).getByText("≈ ₦1.9m")).toBeInTheDocument();
    expect(within(head).getByText(/\+18\.4%/)).toHaveTextContent("+18.4% vs the 30 days before");
    expect(screen.getByRole("img", { name: /^Earnings .* and top-ups/ })).toBeInTheDocument();
  });

  it("keeps top-ups, 5SIM spend and balances out of the headline", async () => {
    setup();
    render(<Dashboard />);
    const head = await screen.findByRole("region", { name: "Earnings" });
    for (const v of ["$3,241.33", "$2,083.00", "$123.00"]) expect(within(head).queryByText(v)).not.toBeInTheDocument();
    const topups = within(figure("Customer top-ups"));
    expect(topups.getByText("$3,241.33")).toBeInTheDocument();
    expect(topups.getByText("≈ ₦4.9m")).toBeInTheDocument();
    expect(topups.getByText("Customers' money until they spend it")).toBeInTheDocument();
    const spend = within(figure("5SIM spend"));
    expect(spend.getByText("$2,083.00")).toBeInTheDocument();
    expect(spend.getByText("≈ ₦3.1m")).toBeInTheDocument();
    // Every figure has a caption, so the three line up along their bottoms.
    expect(spend.getByText("Paid to 5SIM for numbers")).toBeInTheDocument();
    const bal = within(figure("Customer balances"));
    expect(bal.getByText("$123.00")).toBeInTheDocument();
    expect(bal.getByText("≈ ₦185k")).toBeInTheDocument();
    expect(bal.getByText("vCredits not spent yet")).toBeInTheDocument();
  });

  it("leaves out the naira figures when there is no naira rate", async () => {
    setup({ ngn_rate_e4: 0 });
    render(<Dashboard />);
    await screen.findByText("$1,240.50");
    expect(screen.queryByText(/≈ ₦/)).not.toBeInTheDocument();
  });

  it("shows the business numbers in the strip", async () => {
    setup();
    render(<Dashboard />);
    await screen.findByText("$1,240.50");
    expect(within(stat("5SIM balance")).getByText("$38.40")).toBeInTheDocument();
    expect(within(stat("Credits customers hold")).getByText("18,450")).toBeInTheDocument();
    expect(within(stat("Credits customers hold")).getByRole("img", { name: "vCredits" })).toBeInTheDocument();
    expect(within(stat("Active orders")).getByText("7")).toBeInTheDocument();
    expect(within(stat("Success rate")).getByText("92.4%")).toBeInTheDocument();
  });

  it("lists best services and what needs attention", async () => {
    setup();
    render(<Dashboard />);
    await screen.findByText("$1,240.50");
    const best = screen.getByRole("region", { name: "Best services" });
    expect(within(best).getByText("whatsapp")).toBeInTheDocument();
    expect(within(best).getByText("214")).toBeInTheDocument();
    expect(within(best).getByText("$483.00")).toBeInTheDocument();
    expect(within(best).getByText("Earnings")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Orders to review/ })).toHaveAttribute("href", "/orders?review=1");
  });

  it("the attention line links to what needs you, and hides when nothing does", async () => {
    setup({ fivesim_balance_usd4: 40000 });
    const { unmount } = render(<Dashboard />);
    await screen.findByText("$1,240.50");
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
    await screen.findByText("$1,240.50");
    await waitFor(() => expect(screen.getByText("$38.40")).toBeInTheDocument());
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
    await screen.findByText("$4.00");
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
    await screen.findByText("$1,240.50");
    expect(m.last("GET /admin/v1/dashboard")!.query.get("period")).toBe("30d");
    await userEvent.setup().click(screen.getByRole("button", { name: "7 days" }));
    expect(navState.replace).toHaveBeenCalledWith("/?period=7d");
  });

  it("reads the period from the URL", async () => {
    navState.search = "period=today";
    const m = setup();
    render(<Dashboard />);
    await screen.findByText("$1,240.50");
    expect(m.last("GET /admin/v1/dashboard")!.query.get("period")).toBe("today");
    expect(screen.getByRole("button", { name: "Today" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByText("Earnings, today")).toBeInTheDocument();
  });

  it("keeps the old figures on screen while another period loads", async () => {
    setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    mockFetch({
      "GET /admin/v1/dashboard": ({ query }) => (query.get("period") === "7d"
        ? gate.then(() => ({ body: { ...base, earnings_usd4: 3_000_000 } })) : { body: base }),
      "GET /admin/v1/settings": { body: { low_balance_usd4: 500000 } },
    });
    const { rerender } = render(<Dashboard />);
    await screen.findByText("$1,240.50");
    navState.search = "period=7d";
    rerender(<Dashboard />);
    expect(screen.getByText("$1,240.50")).toBeInTheDocument();
    expect(screen.queryByRole("status", { name: "Loading" })).not.toBeInTheDocument();
    release();
    expect(await screen.findByText("$300.00")).toBeInTheDocument();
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
    await screen.findByText("$1,240.50");
    expect(screen.queryByText(/vs the/)).not.toBeInTheDocument();
  });

  it("a brand-new install reads calmly: zeros, a flat chart, no change figure", async () => {
    setup({
      earnings_usd4: 0, topups_usd4: 0, spend_usd4: 0, balances_usd4: 0, credits_held: 0, top_services: [],
      review_queue: 0, open_reconcile: 0, open_alerts: [],
      series: series(30, 0), previous: { earnings_usd4: 0, topups_usd4: 0, spend_usd4: 0 },
    });
    const { container } = render(<Dashboard />);
    expect(await screen.findByText("No earnings or top-ups in this period")).toBeInTheDocument();
    expect(screen.queryByText(/vs the/)).not.toBeInTheDocument();
    expect(container.innerHTML).not.toMatch(/NaN|Infinity/);
  });
});
