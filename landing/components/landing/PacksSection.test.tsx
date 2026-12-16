import { beforeEach, describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { PacksSection } from "./PacksSection";
import { mockFetch } from "@/test/mockFetch";

const naira = { currency: { code: "NGN", symbol: "₦", digits: 2 }, packs: [
  { id: 1, name: "Starter", credits: 500, badge: "", price_minor: 300000 },
  { id: 2, name: "Plus", credits: 1200, badge: "Best value", price_minor: 700000 },
] };
const kenyan = { currency: { code: "KES", symbol: "KSh", digits: 2 }, packs: [
  { id: 1, name: "Starter", credits: 500, badge: "", price_minor: 68000 },
] };
const dollars = { currency: { code: "USD", symbol: "$", digits: 2 }, packs: [
  { id: 1, name: "Starter", credits: 500, badge: "", price_minor: 499 },
] };
const whatsapp = { name: "WhatsApp", from: 24 };

beforeEach(() => {
  window.history.replaceState(null, "", "/");
});

describe("PacksSection", () => {
  it("packs show in the visitor's currency with 'About n WhatsApp numbers'", async () => {
    const m = mockFetch({ "GET /v1/packs": { body: naira } });
    render(<PacksSection perApp={whatsapp} timeZone="Africa/Lagos" />);
    const list = await screen.findByRole("list", { name: "vCredit packs" });
    const first = within(list).getByText("₦3,000").closest("li") as HTMLElement;
    expect(within(first).getByText("500")).toBeInTheDocument();
    expect(within(first).getByText("About 20 WhatsApp numbers")).toBeInTheDocument();
    const second = within(list).getByText("₦7,000").closest("li") as HTMLElement;
    expect(within(second).getByText("Best value")).toBeInTheDocument();
    expect(within(second).getByText("About 50 WhatsApp numbers")).toBeInTheDocument();
    expect(screen.getByText("Prices in Nigerian Naira")).toBeInTheDocument();
    expect(m.last("GET /v1/packs")?.query.get("country")).toBe("NG");
  });

  it("prices packs in shillings for a visitor in Kenya and dollars elsewhere", async () => {
    const m = mockFetch({ "GET /v1/packs": ({ query }) => ({ body: query.get("country") === "KE" ? kenyan : dollars }) });
    const { unmount } = render(<PacksSection perApp={whatsapp} timeZone="Africa/Nairobi" />);
    expect(await screen.findByText("KSh 680")).toBeInTheDocument();
    unmount();
    render(<PacksSection perApp={whatsapp} timeZone="Europe/Paris" />);
    expect(await screen.findByText("$4.99")).toBeInTheDocument();
    expect(m.last("GET /v1/packs")?.query.get("country")).toBe("ZZ");
  });

  it("Create account to top up opens sign-up and comes back to the wallet", async () => {
    mockFetch({ "GET /v1/packs": { body: naira } });
    render(<PacksSection perApp={whatsapp} timeZone="Africa/Lagos" />);
    await userEvent.click(screen.getByRole("button", { name: "Create account to top up" }));
    const q = new URLSearchParams(window.location.search);
    expect(q.get("sheet")).toBe("create-account");
    expect(q.get("next")).toBe("/wallet/");
    expect(screen.getByText("Pay by card, bank transfer or mobile money through Korapay. vCredits don't expire while your account is open.")).toBeInTheDocument();
  });

  it("stays quiet when there is no currency or the API is down", async () => {
    const m = mockFetch({ "GET /v1/packs": { status: 502, body: {} } });
    render(<PacksSection perApp={whatsapp} timeZone="Africa/Lagos" />);
    await waitFor(() => expect(m.calls.length).toBe(1));
    expect(screen.getByRole("heading", { name: "Top up once, spend on any app" })).toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "vCredit packs" })).toBeNull();
    expect(screen.queryByText(/error|failed|couldn/i)).toBeNull();
  });
});
