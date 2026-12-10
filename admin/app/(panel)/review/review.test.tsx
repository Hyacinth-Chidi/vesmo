import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import ReviewPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "@/lib/session";

const items = [
  { id: 7, kind: "payment-review", ref: "VSM1", detail: "paid ₦5.99, too little for any credits", created_at: "2026-12-09T10:00:00Z", resolved_at: null },
  { id: 8, kind: "play-unlinked", ref: "PLAYABC", detail: "Play purchase GPA.1 of pack_500 has no Vesmo account", created_at: "2026-12-09T11:00:00Z", resolved_at: null },
];
const alerts = [{ id: 3, key: "fivesim-balance", message: "5SIM balance is low", count: 4, first_at: "2026-12-09T08:00:00Z", last_at: "2026-12-09T10:00:00Z", resolved_at: null }];

function setup() {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  let resolved = false;
  const m = mockFetch({
    "GET /admin/v1/reconcile": () => ({ body: { items: resolved ? items.slice(1) : items } }),
    "POST /admin/v1/reconcile/7/resolve": () => { resolved = true; return { body: { ok: true } }; },
    "GET /admin/v1/alerts": { body: { alerts } },
    "POST /admin/v1/alerts/3/resolve": { body: { ok: true } },
    "GET /admin/v1/orders": { body: { orders: [{ id: 1 }, { id: 2 }] } },
  });
  return m;
}

describe("review page", () => {
  it("reviewKindLabels", async () => {
    setup();
    render(<ReviewPage />);
    expect(await screen.findByText("Google Play purchase with no customer")).toBeInTheDocument();
    expect(screen.getByText("Payment needs a look")).toBeInTheDocument();
    expect(screen.getByText("5SIM balance is low")).toBeInTheDocument();
    expect(screen.getByText(/4 times/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /2 orders waiting for review/ })).toHaveAttribute("href", "/orders?review=1");
  });

  it("reviewResolveItem", async () => {
    const m = setup();
    render(<ReviewPage />);
    const u = userEvent.setup();
    const buttons = await screen.findAllByRole("button", { name: "Mark handled" });
    await u.click(buttons[0]);
    await u.click(screen.getByRole("button", { name: "Yes, handled" }));
    await waitFor(() => expect(m.last("POST /admin/v1/reconcile/7/resolve")).toBeTruthy());
    await waitFor(() => expect(screen.queryByText("Payment needs a look")).not.toBeInTheDocument());
  });

  it("alertsShowResolvedToggle", async () => {
    const m = setup();
    render(<ReviewPage />);
    await screen.findByText("5SIM balance is low");
    expect(m.last("GET /admin/v1/alerts")!.query.get("open")).toBe("1");
    await userEvent.setup().click(screen.getByRole("checkbox", { name: "Show resolved alerts" }));
    await waitFor(() => expect(m.last("GET /admin/v1/alerts")!.query.get("open")).toBeNull());
  });

  it("resolves an alert", async () => {
    const m = setup();
    render(<ReviewPage />);
    await userEvent.setup().click(await screen.findByRole("button", { name: "Resolve" }));
    await waitFor(() => expect(m.last("POST /admin/v1/alerts/3/resolve")).toBeTruthy());
  });
});
