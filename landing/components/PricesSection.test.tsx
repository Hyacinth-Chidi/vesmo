import { describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import PricesSection from "./PricesSection";
import { mockFetch } from "@/test/mockFetch";

const packs = { currency: { code: "NGN", symbol: "₦", digits: 2 }, packs: [
  { id: 1, name: "Starter", credits: 500, badge: "", price_minor: 300000, korapay_kobo: 300000, play: null },
  { id: 2, name: "Plus", credits: 2000, badge: "Best value", price_minor: 1100000, korapay_kobo: 1100000, play: null },
] };
const kenyan = { currency: { code: "KES", symbol: "KSh", digits: 2 }, packs: [
  { id: 1, name: "Starter", credits: 500, badge: "", price_minor: 68000, korapay_kobo: 300000, play: null },
] };
const dollars = { currency: { code: "USD", symbol: "$", digits: 2 }, packs: [
  { id: 1, name: "Starter", credits: 500, badge: "", price_minor: 499, korapay_kobo: 300000, play: null },
] };
const popular = { services: [
  { slug: "whatsapp", name: "WhatsApp", from_credits: 40, in_stock: true, country_count: 134, popular: true },
  { slug: "telegram", name: "Telegram", from_credits: 37, in_stock: true, country_count: 121, popular: true },
  { slug: "oldapp", name: "OldApp", from_credits: null, in_stock: false, country_count: 0, popular: true },
] };

describe("prices section", () => {
  it("shows live packs in vCredits with their naira price in Nigeria", async () => {
    const m = mockFetch({ "GET /v1/packs": { body: packs }, "GET /v1/catalog/services": { body: popular } });
    render(<PricesSection timeZone="Africa/Lagos" />);
    const list = await screen.findByRole("list", { name: "vCredit packs" });
    expect(within(list).getByText("500")).toBeInTheDocument();
    expect(within(list).getByText("₦3,000")).toBeInTheDocument();
    expect(within(list).getByText("2,000")).toBeInTheDocument();
    expect(within(list).getByText("₦11,000")).toBeInTheDocument();
    expect(within(list).getByText("Best value")).toBeInTheDocument();
    expect(within(list).getAllByRole("img", { name: "vCredits" })).toHaveLength(2);
    expect(m.last("GET /v1/packs")?.query.get("country")).toBe("NG");
  });

  it("prices packs in shillings for a visitor in Kenya", async () => {
    const m = mockFetch({ "GET /v1/packs": { body: kenyan }, "GET /v1/catalog/services": { body: popular } });
    render(<PricesSection timeZone="Africa/Nairobi" />);
    const list = await screen.findByRole("list", { name: "vCredit packs" });
    expect(within(list).getByText("KSh 680")).toBeInTheDocument();
    expect(m.last("GET /v1/packs")?.query.get("country")).toBe("KE");
  });

  it("prices packs in US dollars for a visitor elsewhere", async () => {
    const m = mockFetch({ "GET /v1/packs": { body: dollars }, "GET /v1/catalog/services": { body: popular } });
    render(<PricesSection timeZone="Europe/Paris" />);
    const list = await screen.findByRole("list", { name: "vCredit packs" });
    expect(within(list).getByText("$4.99")).toBeInTheDocument();
    expect(m.last("GET /v1/packs")?.query.get("country")).toBe("ZZ");
  });

  it("shows no packs where there is no currency to pay in", async () => {
    const m = mockFetch({ "GET /v1/packs": { body: { currency: null, packs: [] } }, "GET /v1/catalog/services": { body: popular } });
    render(<PricesSection timeZone="Europe/Paris" />);
    expect(await screen.findByText("Telegram")).toBeInTheDocument();
    await waitFor(() => expect(m.calls.length).toBe(2));
    expect(screen.queryByRole("list", { name: "vCredit packs" })).toBeNull();
  });

  it("shows popular apps with logos and the cheapest from-price", async () => {
    const m = mockFetch({ "GET /v1/packs": { body: packs }, "GET /v1/catalog/services": { body: popular } });
    render(<PricesSection timeZone="Africa/Lagos" />);
    expect(await screen.findByText("Telegram")).toBeInTheDocument();
    expect(screen.getByText("WhatsApp")).toBeInTheDocument();
    expect(screen.queryByText("OldApp")).toBeNull();
    expect(screen.getByTestId("from-price")).toHaveTextContent("37");
    const logo = document.querySelector('img[src="/v1/logos/whatsapp"]');
    expect(logo).not.toBeNull();
    expect(m.last("GET /v1/catalog/services")?.query.get("popular")).toBe("1");
  });

  it("stays quiet when the API is down", async () => {
    const m = mockFetch({ "GET /v1/packs": { status: 502, body: {} }, "GET /v1/catalog/services": { status: 502, body: {} } });
    render(<PricesSection timeZone="Africa/Lagos" />);
    await waitFor(() => expect(m.calls.length).toBe(2));
    expect(screen.getByRole("heading", { name: "Pay in your currency, spend vCredits" })).toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "vCredit packs" })).toBeNull();
    expect(screen.queryByText(/error|failed|couldn/i)).toBeNull();
  });
});
