import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import PaymentsPage from "./page";
import PaymentView from "./view/page";
import { mockFetch } from "@/test/mockFetch";
import { navState } from "@/test/nav";
import { setSession } from "@/lib/session";
import type { PaymentRow } from "@/lib/types";

const signIn = () => setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });

const pay = (over: Partial<PaymentRow> = {}): PaymentRow => ({
  id: 4, public_id: "p-4", reference: "VSM0123456789ABCDEF01", user_id: 9, email: "c@x.com", provider: "korapay",
  status: "succeeded", pack_credits: 500, currency: "NGN", expected_kobo: 300000, paid_kobo: 300000, provider_fee_kobo: 4500,
  paid_usd4: 20000, fees_usd4: 2500,
  google_fee_kobo: 33000, credits_granted: 500, provider_ref: "KPY-1", has_billing_choice_token: true,
  google_reported_at: null, google_report_error: null, google_refund_reported_at: null, note: "",
  created_at: "2026-12-09T10:00:00Z", settled_at: "2026-12-09T10:01:00Z", play_currency: null, play_total_micros: null, ...over,
});

describe("payments list", () => {
  it("paymentsUnreportedToggle", async () => {
    signIn();
    const m = mockFetch({ "GET /admin/v1/payments": { body: { payments: [pay()] } } });
    render(<PaymentsPage />);
    await screen.findAllByText("VSM0123456789ABCDEF01");
    await userEvent.setup().click(screen.getByRole("checkbox", { name: "Not yet reported to Google" }));
    expect(navState.replace).toHaveBeenCalledWith("/payments?unreported=1");
    expect(m.calls[0].query.get("unreported")).toBeNull();
  });

  it("shows the unreported count banner", async () => {
    signIn();
    navState.search = "unreported=1";
    const m = mockFetch({ "GET /admin/v1/payments": { body: { payments: [pay()] } } });
    render(<PaymentsPage />);
    expect(await screen.findByText("1 Korapay purchase not yet reported to Google")).toBeInTheDocument();
    expect(m.calls[0].query.get("unreported")).toBe("1");
  });
});

describe("payments in other currencies", () => {
  const kes = pay({ currency: "KES", expected_kobo: 68000, paid_kobo: 68000, provider_fee_kobo: 1360, google_fee_kobo: 7480,
    paid_usd4: 50000, fees_usd4: 6100 });

  it("lists the amount in its currency and in dollars", async () => {
    signIn();
    mockFetch({ "GET /admin/v1/payments": { body: { payments: [kes] } } });
    render(<PaymentsPage />);
    expect((await screen.findAllByText("KSh 680.00")).length).toBeGreaterThan(0);
    expect(screen.getAllByText("$5.00").length).toBeGreaterThan(0);
  });

  it("shows an older payment without a dollar value", async () => {
    signIn();
    mockFetch({ "GET /admin/v1/payments": { body: { payments: [pay({ paid_usd4: null, fees_usd4: null })] } } });
    render(<PaymentsPage />);
    expect((await screen.findAllByText("₦3,000.00")).length).toBeGreaterThan(0);
  });

  const play = (over: Partial<PaymentRow> = {}) => pay({ provider: "play", currency: "USD", expected_kobo: 349, paid_kobo: 349,
    provider_fee_kobo: 0, google_fee_kobo: 52, paid_usd4: 34900, fees_usd4: 5200, provider_ref: "GPA.1",
    has_billing_choice_token: false, ...over });
  const playEUR = play({ play_currency: "EUR", play_total_micros: 4990000, paid_usd4: 54239, fees_usd4: 15543 });

  it("shows what the Google buyer paid, or the dollar estimate", async () => {
    signIn();
    mockFetch({ "GET /admin/v1/payments": { body: { payments: [playEUR, play({ id: 5, reference: "PLAY2", provider_ref: "GPA.2" })] } } });
    render(<PaymentsPage />);
    expect((await screen.findAllByText("€4.99")).length).toBeGreaterThan(0);
    expect(screen.getAllByText("$3.49").length).toBeGreaterThan(0);
  });

  it("details what the Google buyer paid", async () => {
    signIn();
    navState.search = "id=4";
    mockFetch({ "GET /admin/v1/payments/4": { body: playEUR } });
    render(<PaymentView />);
    expect((await screen.findAllByText("€4.99")).length).toBeGreaterThan(0);
  });

  it("details the money in its currency and in dollars", async () => {
    signIn();
    navState.search = "id=4";
    mockFetch({ "GET /admin/v1/payments/4": { body: kes } });
    render(<PaymentView />);
    expect((await screen.findAllByText("KSh 680.00")).length).toBe(2);
    expect(screen.getByText("KSh 591.60")).toBeInTheDocument();
    expect(screen.getByText("$5.00")).toBeInTheDocument();
    expect(screen.getByText("$4.39")).toBeInTheDocument();
  });
});

describe("payment detail", () => {
  it("paymentReverse", async () => {
    signIn();
    navState.search = "id=4";
    const m = mockFetch({
      "GET /admin/v1/payments/4": { body: pay() },
      "POST /admin/v1/payments/4/reverse": { body: pay({ status: "reversed" }) },
    });
    render(<PaymentView />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Reverse" }));
    expect(screen.getByText(/Takes back 500 credits/)).toBeInTheDocument();
    await u.type(screen.getByLabelText("Reason"), "chargeback");
    await u.click(screen.getByRole("button", { name: "Reverse payment" }));
    await waitFor(() => expect(m.last("POST /admin/v1/payments/4/reverse")?.body).toEqual({ reason: "chargeback" }));
  });

  it("paymentNet", async () => {
    signIn();
    navState.search = "id=4";
    mockFetch({ "GET /admin/v1/payments/4": { body: pay() } });
    render(<PaymentView />);
    expect(await screen.findByText("₦2,625.00")).toBeInTheDocument();
    expect(screen.getByText("Not reported yet")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Check again" })).not.toBeInTheDocument();
  });

  it("paymentRecheckProviderError", async () => {
    signIn();
    navState.search = "id=4";
    mockFetch({
      "GET /admin/v1/payments/4": { body: pay({ status: "pending", paid_kobo: null, credits_granted: null, settled_at: null }) },
      "POST /admin/v1/payments/4/recheck": { status: 502, body: { error: { code: "provider_error", message: "The payment provider could not be checked: timeout" } } },
    });
    render(<PaymentView />);
    await userEvent.setup().click(await screen.findByRole("button", { name: "Check again" }));
    expect(await screen.findByText("The payment provider could not be checked: timeout")).toBeInTheDocument();
    expect(screen.getByText("VSM0123456789ABCDEF01")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Reverse" })).not.toBeInTheDocument();
  });
});
