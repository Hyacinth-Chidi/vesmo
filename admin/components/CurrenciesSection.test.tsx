import { describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import CurrenciesSection from "./CurrenciesSection";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "@/lib/session";
import type { CurrencyRow } from "@/lib/types";

const DAY = 86_400_000;
const ago = (ms: number) => new Date(Date.now() - ms).toISOString();

function currencies(): CurrencyRow[] {
  const row = (code: string, symbol: string, digits: number, over: Partial<CurrencyRow> = {}): CurrencyRow => ({
    code, symbol, digits, enabled: false, rate_e4: 0, rate_at: null, pinned_rate_e4: null,
    margin_bp: 500, step_minor: 100, min_minor: 0, stale: false, ...over,
  });
  return [
    row("EGP", "E£", 2), row("GHS", "GH₵", 2),
    row("KES", "KSh", 2, { rate_e4: 129_500_000, rate_at: ago(3 * DAY + 3_600_000), step_minor: 500, enabled: false }),
    row("NGN", "₦", 2, { enabled: true, rate_e4: 1_500_000_000, rate_at: ago(3_600_000), step_minor: 5000, min_minor: 10000 }),
    row("TZS", "TSh", 2), row("USD", "$", 2, { enabled: true, rate_e4: 1_000_000, margin_bp: 0, step_minor: 1 }),
    row("XAF", "FCFA", 0), row("XOF", "CFA", 0), row("ZAR", "R", 2),
  ];
}

function setup(state = currencies()) {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  const put = ({ body }: { body: unknown }, code: string) => {
    const c = state.find((x) => x.code === code)!;
    Object.assign(c, body as object);
    return { body: c };
  };
  return mockFetch({
    "GET /admin/v1/currencies": () => ({
      body: { currencies: state.map((c) => ({ ...c })), source: { name: "ExchangeRate-API", url: "https://www.exchangerate-api.com" } },
    }),
    "PUT /admin/v1/currencies/KES": (r) => put(r, "KES"),
    "PUT /admin/v1/currencies/NGN": (r) => put(r, "NGN"),
    "PUT /admin/v1/currencies/GHS": {
      status: 400, body: { error: { code: "no_rate", message: "GHS has no exchange rate yet. Pin a rate to sell in it." } },
    },
  });
}

const row = (code: string) => screen.getByText(code).closest("[data-currency]") as HTMLElement;

describe("currencies section", () => {
  it("lists every currency with its rate, age and margin", async () => {
    setup();
    render(<CurrenciesSection />);
    expect(await screen.findByText("NGN")).toBeInTheDocument();
    expect(document.querySelectorAll("[data-currency]")).toHaveLength(9);
    const ngn = within(row("NGN"));
    expect(ngn.getByText("₦1,500.00 per $1")).toBeInTheDocument();
    expect(ngn.getByText("Updated today")).toBeInTheDocument();
    expect(ngn.getByText("5% margin")).toBeInTheDocument();
    expect(within(row("KES")).getByText("KSh 129.50 per $1")).toBeInTheDocument();
    expect(within(row("EGP")).getByText("No rate yet")).toBeInTheDocument();
    expect(within(row("USD")).getByText("Base currency")).toBeInTheDocument();
    expect(screen.getByRole("switch", { name: "Sell in NGN" })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("switch", { name: "Sell in KES" })).toHaveAttribute("aria-checked", "false");
  });

  it("marks a stale rate with its age", async () => {
    const state = currencies();
    Object.assign(state.find((c) => c.code === "KES")!, { enabled: true, stale: true });
    setup(state);
    render(<CurrenciesSection />);
    await screen.findByText("KES");
    expect(within(row("KES")).getByText("3 days old")).toBeInTheDocument();
  });

  it("credits the rates feed with a link", async () => {
    setup();
    render(<CurrenciesSection />);
    const link = await screen.findByRole("link", { name: "Rates by ExchangeRate-API" });
    expect(link).toHaveAttribute("href", "https://www.exchangerate-api.com");
  });

  it("switches a currency on", async () => {
    const m = setup();
    render(<CurrenciesSection />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("switch", { name: "Sell in KES" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/currencies/KES")?.body).toEqual({ enabled: true }));
    await waitFor(() => expect(screen.getByRole("switch", { name: "Sell in KES" })).toHaveAttribute("aria-checked", "true"));
  });

  it("says why a currency can't be switched on", async () => {
    setup();
    render(<CurrenciesSection />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("switch", { name: "Sell in GHS" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("GHS has no exchange rate yet. Pin a rate to sell in it.");
  });

  it("pins a rate, then clears it", async () => {
    const m = setup();
    render(<CurrenciesSection />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Edit NGN" }));
    await u.type(screen.getByLabelText("Pinned rate (₦ per $1)"), "1,600");
    await u.click(screen.getByRole("button", { name: "Save NGN" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/currencies/NGN")?.body).toEqual({ pinned_rate_e4: 1_600_000_000 }));
    expect(await within(row("NGN")).findByText("Pinned")).toBeInTheDocument();
    expect(within(row("NGN")).getByText("₦1,600.00 per $1")).toBeInTheDocument();

    await u.click(screen.getByRole("button", { name: "Edit NGN" }));
    const pin = screen.getByLabelText("Pinned rate (₦ per $1)");
    expect(pin).toHaveValue("1600");
    await u.clear(pin);
    await u.click(screen.getByRole("button", { name: "Save NGN" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/currencies/NGN")?.body).toEqual({ pinned_rate_e4: null }));
    expect(await within(row("NGN")).findByText("Updated today")).toBeInTheDocument();
  });

  it("saves the margin, rounding step and minimum in the currency's units", async () => {
    const m = setup();
    render(<CurrenciesSection />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Edit KES" }));
    const margin = screen.getByLabelText("Margin (%)");
    await u.clear(margin);
    await u.type(margin, "3.5");
    const step = screen.getByLabelText("Rounding step (KSh)");
    expect(step).toHaveValue("5");
    await u.clear(step);
    await u.type(step, "10");
    const min = screen.getByLabelText("Minimum charge (KSh)");
    await u.clear(min);
    await u.type(min, "50");
    await u.click(screen.getByRole("button", { name: "Save KES" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/currencies/KES")?.body)
      .toEqual({ margin_bp: 350, step_minor: 1000, min_minor: 5000 }));
  });

  it("rejects a bad number before saving", async () => {
    const m = setup();
    render(<CurrenciesSection />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Edit NGN" }));
    await u.type(screen.getByLabelText("Pinned rate (₦ per $1)"), "abc");
    await u.click(screen.getByRole("button", { name: "Save NGN" }));
    expect(await screen.findByText("Use a number with at most 6 decimals")).toBeInTheDocument();
    expect(m.last("PUT /admin/v1/currencies/NGN")).toBeUndefined();
  });

  it("has no pinned rate for US dollars", async () => {
    setup();
    render(<CurrenciesSection />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("button", { name: "Edit USD" }));
    expect(screen.queryByLabelText("Pinned rate ($ per $1)")).not.toBeInTheDocument();
    expect(screen.getByLabelText("Margin (%)")).toBeInTheDocument();
  });
});
