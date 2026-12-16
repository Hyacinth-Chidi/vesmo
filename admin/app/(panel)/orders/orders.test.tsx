import { describe, expect, it } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import OrdersPage from "./page";
import OrderView from "./view/page";
import { mockFetch } from "@/test/mockFetch";
import { navState } from "@/test/nav";
import { setSession } from "@/lib/session";
import { queryClient } from "@/lib/queryClient";
import type { OrderDetail, OrderRow } from "@/lib/types";

const signIn = () => setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });

const row: OrderRow = {
  id: 5, public_id: "6f1c7a2e-0000-4000-8000-000000000005", user_id: 9, email: "c@x.com", product: "whatsapp",
  country: "usa", status: "COMPLETED", credits: 302, cost_usd4: 6000, phone: "+15550001234", needs_review: true,
  created_at: "2026-12-09T10:00:00Z",
};

const detail = (over: Partial<OrderDetail> = {}): OrderDetail => ({
  ...row, fivesim_id: 5001, operator: "virtual8", max_cost_usd4: 7000, credit_value_usd6: 3667,
  expires_at: "2026-12-09T10:20:00Z", problem_note: "not my code",
  sms: [{ sender: "WhatsApp", text: "Your WhatsApp code is 123-456", code: "123456", received_at: "2026-12-09T10:02:00Z" }],
  events: [{ from: null, to: "CREATED", note: "", at: "2026-12-09T10:00:00Z" }, { from: "ACTIVE", to: "COMPLETED", note: "sms", at: "2026-12-09T10:02:00Z" }],
  ledger: [{ id: 1, user_id: 9, kind: "purchase", amount: -302, order_id: 5, payment_id: null, admin_id: null, reason: "", created_at: "2026-12-09T10:00:00Z" }],
  ...over,
});

describe("orders list", () => {
  it("ordersListFiltersInURL", async () => {
    signIn();
    const m = mockFetch({ "GET /admin/v1/orders": { body: { orders: [row] } } });
    render(<OrdersPage />);
    expect((await screen.findAllByText("c@x.com")).length).toBeGreaterThan(0);
    await userEvent.setup().click(screen.getByRole("checkbox", { name: "Needs review" }));
    expect(navState.replace).toHaveBeenCalledWith("/orders?review=1");
    expect(m.calls[0].query.get("limit")).toBe("50");
  });

  it("shows app logos and vCredit prices", async () => {
    signIn();
    mockFetch({ "GET /admin/v1/orders": { body: { orders: [row] } } });
    render(<OrdersPage />);
    await screen.findAllByText("c@x.com");
    expect(document.querySelector('img[src="/v1/logos/whatsapp"]')).not.toBeNull();
    expect(screen.getAllByRole("img", { name: "vCredits" }).length).toBeGreaterThan(0);
    expect(screen.getAllByText("302").length).toBeGreaterThan(0);
  });

  it("reads filters from the URL", async () => {
    signIn();
    navState.search = "status=ACTIVE&q=%2B1555";
    const m = mockFetch({ "GET /admin/v1/orders": { body: { orders: [] } } });
    render(<OrdersPage />);
    expect(await screen.findAllByText("No orders match.")).not.toHaveLength(0);
    expect(m.calls[0].query.get("status")).toBe("ACTIVE");
    expect(m.calls[0].query.get("q")).toBe("+1555");
  });

  it("search submits to the URL", async () => {
    signIn();
    mockFetch({ "GET /admin/v1/orders": { body: { orders: [] } } });
    render(<OrdersPage />);
    const u = userEvent.setup();
    await u.type(screen.getByRole("searchbox"), "a@x.com{Enter}");
    expect(navState.replace).toHaveBeenCalledWith("/orders?q=a%40x.com");
  });
});

describe("order detail", () => {
  it("orderDetailRefund", async () => {
    signIn();
    navState.search = "id=5";
    const m = mockFetch({
      "GET /admin/v1/orders/5": ({ call }) => ({ body: call === 1 ? detail() : detail({ status: "REFUNDED", needs_review: false }) }),
      "POST /admin/v1/orders/5/refund": { body: detail({ status: "REFUNDED" }) },
    });
    render(<OrderView />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Refund" }));
    await u.type(screen.getByLabelText("Reason"), "SMS was spam");
    await u.click(screen.getByRole("button", { name: "Refund 302 credits" }));
    await waitFor(() => expect(m.last("POST /admin/v1/orders/5/refund")?.body).toEqual({ reason: "SMS was spam" }));
    await waitFor(() => expect(m.calls.filter((c) => c.method === "GET").length).toBe(2));
    expect(screen.queryByRole("button", { name: "Refund" })).not.toBeInTheDocument();
  });

  it("no refund button for an active order", async () => {
    signIn();
    navState.search = "id=5";
    mockFetch({ "GET /admin/v1/orders/5": { body: detail({ status: "ACTIVE", needs_review: false }) } });
    render(<OrderView />);
    await screen.findByText("+15550001234");
    expect(screen.queryByRole("button", { name: "Refund" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Mark reviewed" })).not.toBeInTheDocument();
  });

  it("orderDetailRecheckShowsRemote", async () => {
    signIn();
    navState.search = "id=5";
    mockFetch({
      "GET /admin/v1/orders/5": { body: detail() },
      "POST /admin/v1/orders/5/recheck": { body: { changed: true, remote: { ID: 5001, Status: "RECEIVED" } } },
    });
    render(<OrderView />);
    await userEvent.setup().click(await screen.findByRole("button", { name: "Check with 5SIM" }));
    expect(await screen.findByText("Updated from 5SIM.")).toBeInTheDocument();
    expect(screen.getByText(/"Status": "RECEIVED"/)).toBeInTheDocument();
  });

  it("orderDetailProfit and SMS", async () => {
    signIn();
    navState.search = "id=5";
    mockFetch({ "GET /admin/v1/orders/5": { body: detail() } });
    render(<OrderView />);
    expect(await screen.findByText("$0.5074")).toBeInTheDocument();
    expect(screen.getByText("$0.003667 per vCredit")).toBeInTheDocument();
    expect(screen.queryByText(/per \$1/)).not.toBeInTheDocument();
    expect(screen.getByText("Your WhatsApp code is 123-456")).toBeInTheDocument();
    expect(screen.getByText("123456")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "c@x.com" })).toHaveAttribute("href", "/customers/view?id=9");
  });

  it("mark reviewed", async () => {
    signIn();
    navState.search = "id=5";
    const m = mockFetch({
      "GET /admin/v1/orders/5": { body: detail() },
      "POST /admin/v1/orders/5/resolve": { body: { ok: true } },
    });
    render(<OrderView />);
    await userEvent.setup().click(await screen.findByRole("button", { name: "Mark reviewed" }));
    await waitFor(() => expect(m.last("POST /admin/v1/orders/5/resolve")).toBeTruthy());
  });

  it("orderDetailNotFound", async () => {
    signIn();
    navState.search = "id=999";
    mockFetch({});
    render(<OrderView />);
    expect(await screen.findByText("This order doesn't exist.")).toBeInTheDocument();
  });
});

describe("skeleton loading", () => {
  it("shows a skeleton only until the first answer", async () => {
    signIn();
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    mockFetch({ "GET /admin/v1/orders": ({ call }) => (call === 1 ? gate.then(() => ({ body: { orders: [row] } })) : { body: { orders: [row] } }) });
    render(<OrdersPage />);
    expect(screen.getByRole("status", { name: "Loading" })).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    release();
    expect((await screen.findAllByText("c@x.com")).length).toBeGreaterThan(0);
    expect(screen.queryByRole("status", { name: "Loading" })).not.toBeInTheDocument();
    await act(async () => { await queryClient.invalidateQueries(); await new Promise((r) => setTimeout(r, 0)); });
    expect(screen.queryByRole("status", { name: "Loading" })).not.toBeInTheDocument();
    expect(screen.getAllByText("c@x.com").length).toBeGreaterThan(0);
  });

  it("the order page shows a skeleton while it loads", async () => {
    signIn();
    navState.search = "id=5";
    mockFetch({ "GET /admin/v1/orders/5": () => new Promise(() => {}) });
    render(<OrderView />);
    expect(await screen.findByRole("status", { name: "Loading" })).toBeInTheDocument();
  });
});
