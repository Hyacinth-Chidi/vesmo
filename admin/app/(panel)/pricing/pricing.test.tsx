import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import PricingPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "@/lib/session";

const settings = {
  fx_kobo_per_usd: 150000, default_markup_bp: 3000, credit_value_kobo: 550, min_price_credits: 10, min_success_rate_bp: 0,
  warnings: [], configured: true,
};

function setup(extra: Record<string, unknown> = {}) {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  return mockFetch({
    "GET /admin/v1/settings": { body: settings },
    "PUT /admin/v1/settings": ({ body }) => ({ body: { ...settings, ...(body as object) } }),
    "GET /admin/v1/fx-history": { body: { history: [{ fx_kobo_per_usd: 150000, admin_id: 1, at: "2026-12-09T09:00:00Z" }] } },
    "GET /admin/v1/markups": { body: { markups: [{ product: "whatsapp", markup_bp: 4000 }] } },
    "GET /admin/v1/services": ({ query }) => ({
      body: { services: query.get("popular") === "1"
        ? [{ slug: "whatsapp", name: "WhatsApp", popular_rank: 1, in_stock: true, country_count: 3 },
           { slug: "telegram", name: "Telegram", popular_rank: 2, in_stock: true, country_count: 2 }]
        : [{ slug: "facebook", name: "Facebook", popular_rank: null, in_stock: true, country_count: 1 }] },
    }),
    "PUT /admin/v1/popular": ({ body }) => ({ body }),
    "PUT /admin/v1/markups/facebook": { body: { product: "facebook", markup_bp: 2500 } },
    ...extra,
  });
}

describe("pricing", () => {
  it("pricingSendsOnlyChanged", async () => {
    const m = setup();
    render(<PricingPage />);
    const u = userEvent.setup();
    const fx = await screen.findByLabelText("Exchange rate (₦ per $1)");
    expect(fx).toHaveValue("1500");
    await u.clear(fx);
    await u.type(fx, "1,600");
    await u.click(screen.getByRole("button", { name: "Save prices" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ fx_kobo_per_usd: 160000 }));
    expect(await screen.findByText("Prices updated.")).toBeInTheDocument();
  });

  it("pricingRejectsBadPercent", async () => {
    const m = setup();
    render(<PricingPage />);
    const u = userEvent.setup();
    const markup = await screen.findByLabelText("Default markup (%)");
    await u.clear(markup);
    await u.type(markup, "30.555");
    await u.click(screen.getByRole("button", { name: "Save prices" }));
    expect(screen.getByText("Use a number with at most 2 decimals")).toBeInTheDocument();
    expect(m.last("PUT /admin/v1/settings")).toBeUndefined();
  });

  it("pricingCreditValueWarning", async () => {
    setup({ "PUT /admin/v1/settings": { body: { ...settings, credit_value_kobo: 600, warning_credits_bought_cheaper: 700 } } });
    render(<PricingPage />);
    const u = userEvent.setup();
    const cv = await screen.findByLabelText("Credit value for pricing (₦ per credit)");
    await u.clear(cv);
    await u.type(cv, "6");
    await u.click(screen.getByRole("button", { name: "Save prices" }));
    expect(await screen.findByText(/Customers hold 700 credits bought at the old, lower value/)).toBeInTheDocument();
  });

  it("popularReorderSaves", async () => {
    const m = setup();
    render(<PricingPage />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Move Telegram up" }));
    await u.click(screen.getByRole("button", { name: "Save popular list" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/popular")?.body).toEqual({ services: ["telegram", "whatsapp"] }));
  });

  it("adds a per-service markup", async () => {
    const m = setup();
    render(<PricingPage />);
    const u = userEvent.setup();
    await screen.findByText("WhatsApp");
    await u.type(screen.getByLabelText("Find a service"), "face{Enter}");
    await u.click(await screen.findByRole("button", { name: "Set markup for Facebook" }));
    await u.type(screen.getByLabelText("Markup for Facebook (%)"), "25");
    await u.click(screen.getByRole("button", { name: "Save markup" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/markups/facebook")?.body).toEqual({ markup_bp: 2500 }));
  });
});
