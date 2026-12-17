import { beforeEach, describe, expect, it, vi } from "vitest";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockFetch } from "@/test/mockFetch";
import { setAccessToken } from "@/lib/client";
import { KORAPAY_SCRIPT } from "@/lib/korapay";
import { WalletView } from "@/components/app/WalletView";
import { me, order, renderSignedIn, signedInRoutes } from "./testkit";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: push, prefetch: vi.fn() }) }));

type Options = Record<string, unknown> & { onSuccess(): void; onFailed(): void; onClose(): void };

const NAIRA = {
  currency: { code: "NGN", symbol: "₦", digits: 2 },
  packs: [
    { id: 1, name: "Starter", credits: 500, badge: "", price_minor: 300000 },
    { id: 2, name: "Popular", credits: 1200, badge: "Best value", price_minor: 700000 },
    { id: 3, name: "Pro", credits: 3000, badge: "", price_minor: 1650000 },
  ],
};
const SHILLINGS = {
  currency: { code: "KES", symbol: "KSh", digits: 2 },
  packs: [{ id: 1, name: "Starter", credits: 500, badge: "", price_minor: 68000 }],
};

function inZone(timeZone: string) {
  vi.spyOn(Intl.DateTimeFormat.prototype, "resolvedOptions").mockReturnValue({
    ...new Intl.DateTimeFormat().resolvedOptions(),
    timeZone,
  });
}

function fakeKorapay() {
  const opened: Options[] = [];
  vi.stubGlobal("Korapay", { initialize: vi.fn((o: Options) => opened.push(o)) });
  return opened;
}

const started = {
  payment_id: "p1",
  reference: "VSM-1",
  provider: "korapay",
  status: "pending",
  credits_granted: null,
  created_at: "2026-12-16T10:00:00Z",
  popup: {
    key: "pk_test_abc",
    reference: "VSM-1",
    amount_minor: 700000,
    currency: "NGN",
    customer: { name: "Ada Obi", email: "ada@example.com" },
    notification_url: "https://vesmo.techfamz.com/v1/webhooks/korapay",
  },
};

/** The wallet's routes; `check` answers POST /v1/payments/p1/check, `meAfter` is the balance once it has. */
function walletRoutes(over: Record<string, unknown> = {}, { check = "succeeded", meAfter = 2450 } = {}) {
  return mockFetch({
    ...signedInRoutes,
    "GET /v1/me": ({ call }) => ({ body: { ...me, balance: call === 1 ? me.balance : meAfter } }),
    "GET /v1/packs": ({ query }) => ({ body: query.get("country") === "KE" ? SHILLINGS : NAIRA }),
    "GET /v1/me/ledger": { body: { entries: [] } },
    "GET /v1/orders": { body: { orders: [] } },
    "POST /v1/payments/korapay": { status: 201, body: started },
    "POST /v1/payments/p1/check": {
      body: { ...started, popup: undefined, status: check, credits_granted: check === "succeeded" ? 1200 : null },
    },
    ...over,
  });
}

const payButton = () => screen.findByRole("button", { name: "Pay ₦7,000" });

beforeEach(() => {
  setAccessToken(null);
  localStorage.clear();
  sessionStorage.clear();
  delete document.documentElement.dataset.session;
  window.history.replaceState(null, "", "/wallet/");
  document.querySelectorAll(`script[src="${KORAPAY_SCRIPT}"]`).forEach((s) => s.remove());
  inZone("Africa/Lagos");
});

describe("WalletView", () => {
  it("packs use the saved country for prices, else the time zone", async () => {
    const m = walletRoutes();
    renderSignedIn(<WalletView />);
    expect(await screen.findByText("₦3,000")).toBeInTheDocument();
    expect(m.last("GET /v1/packs")!.query.get("country")).toBe("NG");
    // The pack with a badge starts selected, and its price is on the Pay button.
    expect(screen.getByRole("radio", { name: /1,200 vCredits/ })).toBeChecked();
    expect(await payButton()).toBeEnabled();
    // Worth: 1,250 × ₦3,000 / 500, in whole naira.
    expect(screen.getByText("vCredits, worth about ₦7,500")).toBeInTheDocument();

    localStorage.setItem("vesmo.priceCountry", "KE");
    const n = walletRoutes();
    renderSignedIn(<WalletView />);
    expect(await screen.findByText("KSh 680")).toBeInTheDocument();
    expect(n.last("GET /v1/packs")!.query.get("country")).toBe("KE");
  });

  it("Pay asks for a pop-up checkout with the shown amount and opens Korapay with the returned details", async () => {
    const opened = fakeKorapay();
    const m = walletRoutes();
    const user = userEvent.setup();
    renderSignedIn(<WalletView />);
    await user.click(await payButton());

    await waitFor(() => expect(opened).toHaveLength(1));
    expect(m.last("POST /v1/payments/korapay")!.body).toEqual({
      pack_id: 2,
      currency: "NGN",
      amount_minor: 700000,
      checkout: "popup",
    });
    expect(opened[0]).toMatchObject({
      key: "pk_test_abc",
      reference: "VSM-1",
      amount: 7000,
      currency: "NGN",
      customer: { name: "Ada Obi", email: "ada@example.com" },
      notification_url: "https://vesmo.techfamz.com/v1/webhooks/korapay",
    });

    // Picking another pack moves the outline and the price on the button.
    opened[0].onClose();
    await user.click(screen.getByRole("radio", { name: /3,000 vCredits/ }));
    expect(await screen.findByRole("button", { name: "Pay ₦16,500" })).toBeEnabled();
  });

  it("Korapay's script loads once, only after Pay is pressed", async () => {
    walletRoutes({}, { check: "pending" });
    const user = userEvent.setup();
    renderSignedIn(<WalletView />);
    const pay = await payButton();
    const scripts = () => document.querySelectorAll(`script[src="${KORAPAY_SCRIPT}"]`);
    expect(scripts()).toHaveLength(0);

    await user.click(pay);
    await waitFor(() => expect(scripts()).toHaveLength(1));
    const opened = fakeKorapay();
    scripts()[0].dispatchEvent(new Event("load"));
    await waitFor(() => expect(opened).toHaveLength(1));
    opened[0].onClose();

    await waitFor(() => expect(pay).toBeEnabled());
    await user.click(pay);
    await waitFor(() => expect(opened).toHaveLength(2));
    expect(scripts()).toHaveLength(1);
  });

  describe("success checks the payment once, toasts by status and rolls the balance", () => {
    it("succeeded: vCredits added and the new balance", async () => {
      const opened = fakeKorapay();
      const m = walletRoutes();
      const user = userEvent.setup();
      renderSignedIn(<WalletView />);
      expect(await screen.findByText("1,250 vCredits")).toBeInTheDocument();
      await user.click(await payButton());
      await waitFor(() => expect(opened).toHaveLength(1));
      opened[0].onSuccess();

      expect(await screen.findByText("1,200 vCredits added")).toBeInTheDocument();
      expect(await screen.findByText("2,450 vCredits")).toBeInTheDocument();
      expect(m.calls.filter((c) => c.path === "/v1/payments/p1/check")).toHaveLength(1);
      // The history reloads with the top-up in it.
      expect(m.calls.filter((c) => c.path === "/v1/me/ledger").length).toBeGreaterThanOrEqual(2);
    });

    it("pending: still processing", async () => {
      const opened = fakeKorapay();
      const m = walletRoutes({}, { check: "pending" });
      const user = userEvent.setup();
      renderSignedIn(<WalletView />);
      await user.click(await payButton());
      await waitFor(() => expect(opened).toHaveLength(1));
      opened[0].onSuccess();

      expect(
        await screen.findByText("Your payment is still processing. Your vCredits arrive as soon as Korapay confirms."),
      ).toBeInTheDocument();
      expect(m.calls.filter((c) => c.path === "/v1/payments/p1/check")).toHaveLength(1);
      expect(screen.getByText("1,250 vCredits")).toBeInTheDocument();
    });

    it("failed: the payment didn't go through", async () => {
      const opened = fakeKorapay();
      walletRoutes({}, { check: "failed" });
      const user = userEvent.setup();
      renderSignedIn(<WalletView />);
      await user.click(await payButton());
      await waitFor(() => expect(opened).toHaveLength(1));
      opened[0].onSuccess();
      expect(await screen.findByText("The payment didn't go through.")).toBeInTheDocument();
    });

    it("Korapay's own failure toasts without asking the server", async () => {
      const opened = fakeKorapay();
      const m = walletRoutes();
      const user = userEvent.setup();
      renderSignedIn(<WalletView />);
      await user.click(await payButton());
      await waitFor(() => expect(opened).toHaveLength(1));
      opened[0].onFailed();
      opened[0].onClose();
      expect(await screen.findByText("The payment didn't go through.")).toBeInTheDocument();
      expect(m.calls.filter((c) => c.path === "/v1/payments/p1/check")).toHaveLength(0);
    });
  });

  it("closing without paying checks once quietly, and a second Pay works", async () => {
    const opened = fakeKorapay();
    const m = walletRoutes({}, { check: "pending" });
    const user = userEvent.setup();
    renderSignedIn(<WalletView />);
    const pay = await payButton();
    await user.click(pay);
    await waitFor(() => expect(opened).toHaveLength(1));
    opened[0].onClose();

    await waitFor(() => expect(m.calls.filter((c) => c.path === "/v1/payments/p1/check")).toHaveLength(1));
    await waitFor(() => expect(pay).toBeEnabled());
    expect(document.querySelector(".toast-layer")).toHaveTextContent(/^$/);

    await user.click(pay);
    await waitFor(() => expect(opened).toHaveLength(2));
  });

  it("a quiet check that finds the money arrived still says so", async () => {
    const opened = fakeKorapay();
    walletRoutes();
    const user = userEvent.setup();
    renderSignedIn(<WalletView />);
    await user.click(await payButton());
    await waitFor(() => expect(opened).toHaveLength(1));
    opened[0].onClose();
    expect(await screen.findByText("1,200 vCredits added")).toBeInTheDocument();
  });

  it("unverified email opens the code sheet", async () => {
    const opened = fakeKorapay();
    walletRoutes({
      "POST /v1/payments/korapay": {
        status: 403,
        body: { error: { code: "email_unverified", message: "Verify your email address before buying vCredits." } },
      },
    });
    const user = userEvent.setup();
    renderSignedIn(<WalletView />);
    await user.click(await payButton());
    await waitFor(() => expect(new URLSearchParams(window.location.search).get("sheet")).toBe("verify-email"));
    expect(opened).toHaveLength(0);
  });

  it("a price change reloads the packs and asks to pay again", async () => {
    let packCalls = 0;
    walletRoutes({
      "GET /v1/packs": () => {
        packCalls += 1;
        const packs = packCalls === 1 ? NAIRA.packs : NAIRA.packs.map((p) => (p.id === 2 ? { ...p, price_minor: 750000 } : p));
        return { body: { ...NAIRA, packs } };
      },
      "POST /v1/payments/korapay": { status: 409, body: { error: { code: "price_changed", message: "Prices just updated." } } },
    });
    const user = userEvent.setup();
    renderSignedIn(<WalletView />);
    await user.click(await payButton());
    expect(await screen.findByText("Prices just updated. Check the new price and pay again.")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Pay ₦7,500" })).toBeInTheDocument();
  });

  it("payments switched off show the server's message", async () => {
    walletRoutes({
      "POST /v1/payments/korapay": {
        status: 503,
        body: { error: { code: "unavailable", message: "Payments are temporarily unavailable. Please try again shortly." } },
      },
    });
    const user = userEvent.setup();
    renderSignedIn(<WalletView />);
    await user.click(await payButton());
    expect(await screen.findByText("Payments are temporarily unavailable. Please try again shortly.")).toBeInTheDocument();
  });

  it("a country without top-ups says so instead of showing packs", async () => {
    walletRoutes({ "GET /v1/packs": { body: { currency: null, packs: [] } } });
    renderSignedIn(<WalletView />);
    expect(await screen.findByText("Top-ups aren't available in your country yet.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Pay/ })).not.toBeInTheDocument();
    expect(screen.queryByText(/worth about/)).not.toBeInTheDocument();
  });

  it("history lists top-ups with what they cost, numbers bought, and refunds with their reason", async () => {
    walletRoutes({
      "GET /v1/me/ledger": {
        body: {
          entries: [
            { id: 4, kind: "refund", amount: 38, created_at: "2026-12-16T09:02:00Z", order_id: "o2", paid: null },
            { id: 3, kind: "purchase", amount: -24, created_at: "2026-12-16T08:14:00Z", order_id: "o1", paid: null },
            { id: 2, kind: "topup", amount: 1200, created_at: "2026-12-14T10:00:00Z", order_id: null, paid: { minor: 700000, currency: "NGN" } },
            { id: 1, kind: "topup", amount: 500, created_at: "2026-12-01T10:00:00Z", order_id: null, paid: { minor: 68000, currency: "KES" } },
          ],
        },
      },
      "GET /v1/orders": {
        body: {
          orders: [
            order({ id: "o1", service: "whatsapp", country: "nigeria", credits: 24, status: "COMPLETED" }),
            order({ id: "o2", service: "google", country: "usa", credits: 38, status: "REFUNDED" }),
          ],
        },
      },
    });
    renderSignedIn(<WalletView />);
    const history = await screen.findByRole("list", { name: "History" });
    await waitFor(() => expect(within(history).getAllByRole("listitem")).toHaveLength(4));
    const rows = within(history).getAllByRole("listitem").map((li) => li.textContent);
    expect(rows[0]).toContain("Refund, no code came");
    expect(rows[0]).toContain("+38");
    expect(rows[1]).toMatch(/WhatsApp number/i);
    expect(rows[1]).toContain("−24");
    expect(rows[2]).toContain("Paid ₦7,000");
    expect(rows[2]).toContain("+1,200");
    expect(rows[3]).toContain("Paid KSh 680");
  });
});
