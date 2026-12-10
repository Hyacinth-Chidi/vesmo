import { describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import Dashboard from "./page";
import { mockFetch } from "@/test/mockFetch";
import { navState } from "@/test/nav";
import { setSession } from "@/lib/session";
import type { Dashboard as D } from "@/lib/types";

const base: D = {
  fivesim_balance_usd4: 12345, cash_in_kobo: 262500, cash_out_kobo: 90000, est_profit_kobo: 76100,
  top_services: [{ product: "whatsapp", orders: 1, est_profit_kobo: 76100 }], credits_held: 500, negative_accounts: 0,
  active_orders: 3, success_rate_bp: 10000, review_queue: 2, open_reconcile: 1,
  open_alerts: [{ id: 1, key: "fivesim-balance", message: "5SIM balance is low", count: 2, first_at: "2026-12-09T09:00:00Z", last_at: "2026-12-09T09:42:00Z", resolved_at: null }],
};

function setup(d: Partial<D> = {}, lowBalance = 50000) {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  return mockFetch({
    "GET /admin/v1/dashboard": { body: { ...base, ...d } },
    "GET /admin/v1/settings": { body: { low_balance_usd4: lowBalance } },
  });
}

const tile = (label: string) => screen.getByText(label).closest("[data-tile]") as HTMLElement;

describe("dashboard", () => {
  it("dashboardShowsFigures", async () => {
    setup();
    render(<Dashboard />);
    expect(await screen.findByText("₦2,625.00")).toBeInTheDocument();
    expect(screen.getAllByText("₦761.00").length).toBeGreaterThan(0);
    expect(screen.getByText("₦900.00")).toBeInTheDocument();
    expect(screen.getByText("100%")).toBeInTheDocument();
    expect(screen.getByText("$1.2345")).toBeInTheDocument();
    expect(within(tile("Credits customers hold")).getByText("500")).toBeInTheDocument();
    expect(within(tile("Credits customers hold")).getByRole("img", { name: "vCredits" })).toBeInTheDocument();
    expect(screen.getByText("5SIM balance is low")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Orders to review/ })).toHaveAttribute("href", "/orders?review=1");
  });

  it("dashboardShowsFiveSimError", async () => {
    setup({ fivesim_balance_usd4: null, fivesim_error: "fivesim: unauthorized" });
    render(<Dashboard />);
    expect(await screen.findByText("5SIM balance unavailable")).toBeInTheDocument();
    expect(screen.getByText("fivesim: unauthorized")).toBeInTheDocument();
    expect(screen.getByText("₦2,625.00")).toBeInTheDocument();
  });

  it("dashboardPeriodSwitch", async () => {
    const m = setup();
    render(<Dashboard />);
    await screen.findByText("₦2,625.00");
    expect(m.last("GET /admin/v1/dashboard")!.query.get("period")).toBe("30d");
    await userEvent.setup().click(screen.getByRole("button", { name: "7 days" }));
    expect(navState.replace).toHaveBeenCalledWith("/?period=7d");
  });

  it("reads the period from the URL", async () => {
    navState.search = "period=today";
    const m = setup();
    render(<Dashboard />);
    await screen.findByText("₦2,625.00");
    expect(m.last("GET /admin/v1/dashboard")!.query.get("period")).toBe("today");
    expect(screen.getByRole("button", { name: "Today" })).toHaveAttribute("aria-pressed", "true");
  });

  it("dashboardLowBalanceWarning", async () => {
    setup({ fivesim_balance_usd4: 40000 });
    render(<Dashboard />);
    await screen.findByText("$4.0000");
    await waitFor(() => expect(tile("5SIM balance")).toHaveAttribute("data-tone", "amber"));
    expect(within(tile("5SIM balance")).getByText(/low/i)).toBeInTheDocument();
  });

  it("negative accounts are shown in red", async () => {
    setup({ negative_accounts: 2 });
    render(<Dashboard />);
    expect(await screen.findByText("2 accounts below zero")).toHaveAttribute("data-tone", "red");
  });
});
