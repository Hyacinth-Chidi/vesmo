import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import CustomersPage from "./page";
import CustomerView from "./view/page";
import { mockFetch } from "@/test/mockFetch";
import { navState } from "@/test/nav";
import { setSession } from "@/lib/session";
import type { UserDetail } from "@/lib/types";

const signIn = () => setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });

const user = (over: Partial<UserDetail> = {}): UserDetail => ({
  id: 9, public_id: "u-9", email: "a@x.com", name: "Ada", balance: 150, email_verified: true, blocked: false,
  created_at: "2026-12-01T10:00:00Z",
  ledger: [{ id: 3, user_id: 9, kind: "adjustment", amount: 100, order_id: null, payment_id: null, admin_id: 1, reason: "goodwill", created_at: "2026-12-09T10:00:00Z" }],
  orders: [], payments: [], ...over,
});

describe("customers list", () => {
  it("searches and links to the detail", async () => {
    signIn();
    const m = mockFetch({ "GET /admin/v1/users": { body: { users: [user()] } } });
    navState.search = "q=a%40x";
    render(<CustomersPage />);
    expect((await screen.findAllByText("a@x.com")).length).toBeGreaterThan(0);
    expect(m.calls[0].query.get("q")).toBe("a@x");
    expect(screen.getAllByRole("link")[0]).toHaveAttribute("href", "/customers/view?id=9");
  });
});

describe("customer detail", () => {
  it("customerAdjust", async () => {
    signIn();
    navState.search = "id=9";
    const m = mockFetch({
      "GET /admin/v1/users/9": { body: user() },
      "POST /admin/v1/users/9/adjust": { body: { user_id: 9, balance: 100 } },
    });
    render(<CustomerView />);
    const u = userEvent.setup();
    const amount = await screen.findByLabelText("Credits to add or remove");
    await u.type(amount, "1.5");
    expect(screen.getByText("Whole credits only")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Adjust credits" })).toBeDisabled();
    await u.clear(amount);
    await u.type(amount, "-50");
    await u.click(screen.getByRole("button", { name: "Adjust credits" }));
    expect(screen.getByText("Remove 50 credits from a@x.com?")).toBeInTheDocument();
    await u.type(screen.getByLabelText("Reason"), "duplicate bonus");
    await u.click(screen.getByRole("button", { name: "Confirm" }));
    await waitFor(() => expect(m.last("POST /admin/v1/users/9/adjust")?.body).toEqual({ credits: -50, reason: "duplicate bonus" }));
    expect(m.calls.filter((c) => c.method === "POST")).toHaveLength(1);
  });

  it("customerAdjustInsufficient", async () => {
    signIn();
    navState.search = "id=9";
    mockFetch({
      "GET /admin/v1/users/9": { body: user() },
      "POST /admin/v1/users/9/adjust": { status: 409, body: { error: { code: "insufficient_credits", message: "That would take the balance below zero." } } },
    });
    render(<CustomerView />);
    const u = userEvent.setup();
    await u.type(await screen.findByLabelText("Credits to add or remove"), "-500");
    await u.click(screen.getByRole("button", { name: "Adjust credits" }));
    await u.type(screen.getByLabelText("Reason"), "x");
    await u.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByText("That would take the balance below zero.")).toBeInTheDocument();
  });

  it("customerBlockToggle", async () => {
    signIn();
    navState.search = "id=9";
    const m = mockFetch({
      "GET /admin/v1/users/9": { body: user({ blocked: true }) },
      "POST /admin/v1/users/9/unblock": { body: { user_id: 9, blocked: false } },
    });
    render(<CustomerView />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Unblock" }));
    await u.click(screen.getByRole("button", { name: "Yes, unblock" }));
    await waitFor(() => expect(m.last("POST /admin/v1/users/9/unblock")).toBeTruthy());
  });

  it("customerNegativeBalanceRed", async () => {
    signIn();
    navState.search = "id=9";
    mockFetch({ "GET /admin/v1/users/9": { body: user({ balance: -400 }) } });
    render(<CustomerView />);
    const bal = await screen.findByText("-400");
    expect(bal.closest("[data-tone]")).toHaveAttribute("data-tone", "red");
    expect(bal.closest("[data-tone]")?.querySelector('[aria-label="vCredits"]')).not.toBeNull();
  });
});
