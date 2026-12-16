import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import PricingPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "@/lib/session";

const settings = {
  fx_kobo_per_usd: 150000, default_markup_bp: 3000, credit_value_kobo: 550, credit_value_usd6: 3667, min_price_credits: 10,
  min_success_rate_bp: 0, floors: [], configured: true,
};

function setup(extra: Record<string, unknown> = {}) {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  return mockFetch({
    "GET /admin/v1/settings": { body: settings },
    "PUT /admin/v1/settings": ({ body }) => ({ body: { ...settings, ...(body as object) } }),
    "GET /admin/v1/markups": { body: { markups: [{ product: "whatsapp", markup_bp: 4000 }] } },
    "GET /admin/v1/services": ({ query }) => ({
      body: { services: query.get("popular") === "1"
        ? [{ slug: "whatsapp", name: "WhatsApp", popular_rank: 1, in_stock: true, country_count: 3 },
           { slug: "telegram", name: "Telegram", popular_rank: 2, in_stock: true, country_count: 2 }]
        : [{ slug: "facebook", name: "Facebook", popular_rank: null, in_stock: true, country_count: 1, logo_source: query.get("q") === "faceup" ? "upload" : null }] },
    }),
    "PUT /admin/v1/popular": ({ body }) => ({ body }),
    "PUT /admin/v1/markups/facebook": { body: { product: "facebook", markup_bp: 2500 } },
    ...extra,
  });
}

describe("pricing", () => {
  it("saves the vCredit value in dollars, and only what changed", async () => {
    const m = setup();
    render(<PricingPage />);
    const u = userEvent.setup();
    const cv = await screen.findByLabelText("vCredit value ($)");
    expect(cv).toHaveValue("0.003667");
    await u.clear(cv);
    await u.type(cv, "$0.003548");
    await u.click(screen.getByRole("button", { name: "Save prices" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/settings")?.body).toEqual({ credit_value_usd6: 3548 }));
    expect(await screen.findByText("Prices updated.")).toBeInTheDocument();
  });

  it("has no naira exchange rate or rate history", async () => {
    setup();
    render(<PricingPage />);
    await screen.findByLabelText("vCredit value ($)");
    expect(screen.queryByLabelText(/Exchange rate/)).not.toBeInTheDocument();
    expect(screen.queryByText("Exchange-rate history")).not.toBeInTheDocument();
  });

  it("rejects more than 6 decimals in the vCredit value", async () => {
    const m = setup();
    render(<PricingPage />);
    const u = userEvent.setup();
    const cv = await screen.findByLabelText("vCredit value ($)");
    await u.clear(cv);
    await u.type(cv, "0.0035481");
    await u.click(screen.getByRole("button", { name: "Save prices" }));
    expect(screen.getByText("Use a number with at most 6 decimals")).toBeInTheDocument();
    expect(m.last("PUT /admin/v1/settings")).toBeUndefined();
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
    setup({ "PUT /admin/v1/settings": { body: { ...settings, credit_value_usd6: 4000, warning_credits_bought_cheaper: 700 } } });
    render(<PricingPage />);
    const u = userEvent.setup();
    const cv = await screen.findByLabelText("vCredit value ($)");
    await u.clear(cv);
    await u.type(cv, "0.004");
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

describe("app logos", () => {
  beforeEach(() => {
    URL.createObjectURL = vi.fn(() => "blob:logo");
    URL.revokeObjectURL = vi.fn();
  });

  async function pick(u: ReturnType<typeof userEvent.setup>, q = "face") {
    await screen.findByText("WhatsApp");
    await u.type(screen.getByLabelText("Find an app for its logo"), `${q}{Enter}`);
    await u.click(await screen.findByRole("button", { name: "Choose Facebook" }));
  }

  it("uploads a logo file with its type", async () => {
    const m = setup({ "PUT /admin/v1/services/facebook/logo": { body: { logo_source: "upload" } } });
    render(<PricingPage />);
    const u = userEvent.setup();
    await pick(u);
    expect(await screen.findByText(/No logo yet/)).toBeInTheDocument();
    const file = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], "fb.png", { type: "image/png" });
    await u.upload(screen.getByLabelText("Upload logo"), file);
    await waitFor(() => expect(m.last("PUT /admin/v1/services/facebook/logo")).toBeDefined());
    const put = m.last("PUT /admin/v1/services/facebook/logo")!;
    expect(put.raw).toBe(file);
    expect(put.headers.get("Content-Type")).toBe("image/png");
    expect(await screen.findByText("Logo uploaded.")).toBeInTheDocument();
  });

  it("refuses a file over 256 KB before sending", async () => {
    const m = setup();
    render(<PricingPage />);
    const u = userEvent.setup();
    await pick(u);
    const big = new File([new Uint8Array(300 * 1024)], "big.png", { type: "image/png" });
    await u.upload(screen.getByLabelText("Upload logo"), big);
    expect(await screen.findByText("The logo must be 256 KB or smaller.")).toBeInTheDocument();
    expect(m.last("PUT /admin/v1/services/facebook/logo")).toBeUndefined();
  });

  it("removes an uploaded logo", async () => {
    const m = setup({
      "GET /admin/v1/services/facebook/logo": { body: {} },
      "DELETE /admin/v1/services/facebook/logo": { body: { logo_source: null } },
    });
    render(<PricingPage />);
    const u = userEvent.setup();
    await pick(u, "faceup");
    expect(await screen.findByText("Your upload")).toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Remove upload" }));
    const dialog = await screen.findByRole("dialog");
    await u.click(within(dialog).getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(m.last("DELETE /admin/v1/services/facebook/logo")).toBeDefined());
  });
});

