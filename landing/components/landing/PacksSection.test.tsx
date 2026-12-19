import { beforeEach, describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { PacksSection, coinCount } from "./PacksSection";
import { stubIntersection } from "@/test/env";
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
const four = { currency: naira.currency, packs: [
  { id: 1, name: "Starter", credits: 500, badge: "", price_minor: 300000 },
  { id: 2, name: "Plus", credits: 1200, badge: "Best value", price_minor: 700000 },
  { id: 3, name: "Pro", credits: 2500, badge: "", price_minor: 1400000 },
  { id: 4, name: "Max", credits: 5000, badge: "", price_minor: 2700000 },
] };
/** The coins in each pack's stack, in the order the packs show. */
const coins = (list: HTMLElement) => [...list.querySelectorAll(".lp-pack")].map((li) => li.querySelectorAll(".lp-stk i").length);
const lagos = () => render(<PacksSection perApp={whatsapp} timeZone="Africa/Lagos" />);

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

  it("stacks grow with the pack: 2, 4, 6, 9 coins", async () => {
    mockFetch({ "GET /v1/packs": { body: four } });
    lagos();
    const list = await screen.findByRole("list", { name: "vCredit packs" });
    expect(coins(list)).toEqual([2, 4, 6, 9]);
    // The badge sits on its stack, and its pack is the one that glows.
    const best = within(list).getByText("Best value");
    expect(best).toHaveClass("lp-badge");
    expect(best.closest(".lp-pack")).toHaveClass("lp-best");
    expect(within(list).getByText("5,000")).toHaveClass("lp-pv");
  });

  it("ranks packs by credits whatever order they come in, and caps stacks at 9 coins", async () => {
    const [p500, p1200, p2500, p5000] = four.packs;
    mockFetch({ "GET /v1/packs": { body: { ...four, packs: [p2500, p500, p5000, p1200] } } });
    lagos();
    const list = await screen.findByRole("list", { name: "vCredit packs" });
    expect(coins(list)).toEqual([6, 2, 9, 4]);
    expect([0, 1, 2, 3, 4, 7].map(coinCount)).toEqual([2, 4, 6, 9, 9, 9]);
  });

  it("loading shows skeleton stacks", async () => {
    mockFetch({ "GET /v1/packs": { body: naira } });
    const { container } = lagos();
    expect(container.querySelectorAll(".lp-pack.lp-sk")).toHaveLength(3);
    await screen.findByRole("list", { name: "vCredit packs" });
    expect(container.querySelectorAll(".lp-sk")).toHaveLength(0);
  });

  it("no IntersectionObserver: coins show without waiting", async () => {
    mockFetch({ "GET /v1/packs": { body: naira } });
    lagos();
    await screen.findByRole("list", { name: "vCredit packs" });
    expect(document.getElementById("prices")).toHaveClass("lp-seen");
  });

  it("the coins drop in once, the first time the section is on screen", async () => {
    const io = stubIntersection(false);
    mockFetch({ "GET /v1/packs": { body: naira } });
    lagos();
    await screen.findByRole("list", { name: "vCredit packs" });
    const prices = document.getElementById("prices");
    expect(prices).not.toHaveClass("lp-seen");
    io.setVisible(true);
    expect(prices).toHaveClass("lp-seen");
    io.setVisible(false);
    expect(prices).toHaveClass("lp-seen");
  });

  it("stays quiet when there is no currency or the API is down", async () => {
    const m = mockFetch({ "GET /v1/packs": { status: 502, body: {} } });
    const { container } = render(<PacksSection perApp={whatsapp} timeZone="Africa/Lagos" />);
    await waitFor(() => expect(m.calls.length).toBe(1));
    await waitFor(() => expect(container.querySelectorAll(".lp-sk")).toHaveLength(0));
    expect(screen.getByRole("heading", { name: "Top up once, spend on any app" })).toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "vCredit packs" })).toBeNull();
    expect(screen.queryByText(/error|failed|couldn/i)).toBeNull();
  });
});
