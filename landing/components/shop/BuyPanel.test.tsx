import { StrictMode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import fixture from "@/test/fixtures/catalog.json";
import { mockFetch } from "@/test/mockFetch";
import { buildIndex, type AppRow, type CatalogExport, type CountryRow } from "@/lib/catalog";
import { setAccessToken, setHint } from "@/lib/client";
import { SessionProvider } from "@/lib/session";
import { ToastHost } from "@/components/Toast";
import SheetHost from "@/components/sheets/SheetHost";
import { BuyPanel } from "@/components/shop/BuyPanel";
import { forgetLivePrices } from "@/lib/livePrices";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: push, prefetch: vi.fn() }) }));

const catalog = fixture as CatalogExport;
const index = buildIndex(catalog);
const popular: AppRow[] = index.apps.filter((a) => a.rank !== null)
  .map((a) => ({ apiSlug: a.apiSlug, slug: a.slug, name: a.name, rank: a.rank, credits: a.from, stock: a.stock }));
const countries: CountryRow[] = index.countries
  .map((c) => ({ apiSlug: c.apiSlug, slug: c.slug, name: c.name, iso: c.iso, prefix: c.prefix, credits: c.from, stock: c.stock }));

const waCountries = {
  body: {
    countries: [
      { slug: "nigeria", name: "Nigeria", iso: "ng", prefix: "+234", credits: 99, success_rate: 61.5, in_stock: true },
      { slug: "usa", name: "United States", iso: "us", prefix: "+1", credits: 302, success_rate: 22.9, in_stock: true },
      { slug: "england", name: "United Kingdom", iso: "gb", prefix: "+44", credits: 450, success_rate: null, in_stock: false },
    ],
  },
};
const me = { id: "u1", email: "ada@example.com", name: "Ada", email_verified: true, balance: 500, support_unread: 0 };
const refreshed = { body: { access_token: "t1", access_expires_at: "2026-12-16T12:00:00Z" } };
const PENDING = "vesmo.pendingBuy";

function renderShop(strict = false) {
  const tree = (
    <SessionProvider>
      <BuyPanel popular={popular} countries={countries} />
      <SheetHost />
      <ToastHost />
    </SessionProvider>
  );
  return render(strict ? <StrictMode>{tree}</StrictMode> : tree);
}

function renderPanel(props: Partial<Parameters<typeof BuyPanel>[0]> = {}) {
  return render(
    <SessionProvider>
      <BuyPanel popular={popular} countries={countries} {...props} />
      <SheetHost />
      <ToastHost />
    </SessionProvider>,
  );
}

/** Twelve countries, Land A to Land L, with more numbers in stock further down the alphabet. */
const twelve: CountryRow[] = Array.from({ length: 12 }, (_, i) => ({
  apiSlug: `land-${i}`, slug: `land-${i}`, name: `Land ${String.fromCharCode(65 + i)}`, iso: "", prefix: "+1", credits: 10 + i, stock: i * 100,
}));
const naira150 = { currency: { code: "NGN", symbol: "₦", digits: 2 }, packs: [{ id: 1, name: "Starter", credits: 150, badge: "", price_minor: 20000 }] };

function rowOf(name: string) {
  return screen.getByText(name).closest("li") as HTMLElement;
}

async function pickWhatsApp() {
  await userEvent.click(screen.getByRole("button", { name: /WhatsApp/ }));
  await screen.findByText("United States");
}

beforeEach(() => {
  push.mockReset();
  forgetLivePrices();
  setAccessToken(null);
  localStorage.clear();
  sessionStorage.clear();
  delete document.documentElement.dataset.session;
  window.history.replaceState(null, "", "/");
});

describe("BuyPanel", () => {
  it("lists popular apps and countries from the build data before the server answers", () => {
    const m = mockFetch({});
    renderShop();
    expect(screen.getByRole("button", { name: /WhatsApp/ })).toHaveTextContent("V 99");
    expect(screen.getByRole("button", { name: /Telegram/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /United Kingdom/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "View all apps" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "View all 5 countries" })).toBeInTheDocument();
    expect(m.calls.filter((c) => c.path !== "/v1/catalog/export")).toHaveLength(0);
  });

  it("swaps the build's prices for today's from the server, in every list", async () => {
    // WhatsApp in Nigeria dropped from 99 to 6 since the site was built.
    const today = { ...catalog, listings: catalog.listings.map((l) => (l.service === "whatsapp" && l.country === "nigeria" ? { ...l, credits: 6 } : l)) };
    mockFetch({
      "GET /v1/catalog/export": { body: today },
      "GET /apps.json": { body: { apps: [{ slug: "whatsapp", name: "WhatsApp", from: 99 }] } },
    });
    renderShop();
    await waitFor(() => expect(screen.getByRole("button", { name: /WhatsApp/ })).toHaveTextContent("V 6"));
    expect(screen.getByRole("button", { name: /Nigeria/ })).toHaveTextContent("V 6");
    expect(screen.getByRole("button", { name: /Telegram/ })).toHaveTextContent("V 120");

    await userEvent.click(screen.getByRole("button", { name: "View all 5 countries" }));
    expect(screen.getByRole("button", { name: /Nigeria/ })).toHaveTextContent("V 6");
    await userEvent.click(screen.getByRole("button", { name: "Back" }));

    await userEvent.click(screen.getByRole("button", { name: "View all apps" }));
    expect(await screen.findByRole("button", { name: /WhatsApp/ })).toHaveTextContent("V 6");
  });

  it("filters the lists as you type", async () => {
    mockFetch({ "GET /v1/catalog/services": { body: { services: [] } } });
    renderShop();
    await userEvent.type(screen.getByRole("searchbox"), "tele");
    expect(screen.getByRole("button", { name: /Telegram/ })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /WhatsApp/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Nigeria/ })).toBeNull();
  });

  it("picking an app loads its countries cheapest first; out-of-stock rows can't be bought", async () => {
    const m = mockFetch({ "GET /v1/catalog/services/whatsapp/countries": waCountries });
    renderShop();
    await pickWhatsApp();
    expect(m.last("GET /v1/catalog/services/whatsapp/countries")?.query.get("sort")).toBe("price");
    const names = screen.getAllByRole("listitem").map((li) => li.textContent ?? "");
    expect(names[0]).toMatch(/Nigeria/);
    expect(names[1]).toMatch(/United States/);
    expect(within(rowOf("Nigeria")).getByRole("button", { name: "Buy for V 99" })).toBeInTheDocument();
    expect(within(rowOf("United Kingdom")).getByText("Out of stock")).toBeInTheDocument();
    expect(within(rowOf("United Kingdom")).queryByRole("button")).toBeNull();
  });

  it("picking a country loads the apps sold there", async () => {
    mockFetch({
      "GET /v1/catalog/countries/nigeria/services": {
        body: { services: [
          { slug: "whatsapp", name: "WhatsApp", credits: 99, in_stock: true, success_rate: 61.5 },
          { slug: "telegram", name: "Telegram", credits: 120, in_stock: true, success_rate: null },
        ] },
      },
    });
    renderShop();
    await userEvent.click(screen.getByRole("button", { name: /Nigeria/ }));
    await screen.findByText("Telegram");
    expect(within(rowOf("Telegram")).getByRole("button", { name: "Buy for V 120" })).toBeInTheDocument();
  });

  it("Buy while signed out opens sign-in and buys exactly once after signing in", async () => {
    const m = mockFetch({
      "GET /v1/catalog/services/whatsapp/countries": waCountries,
      "POST /v1/auth/login": { body: { ...refreshed.body, me } },
      "POST /v1/orders": { status: 201, body: { id: "o1", status: "active" } },
    });
    renderShop();
    await pickWhatsApp();
    await userEvent.click(within(rowOf("Nigeria")).getByRole("button", { name: "Buy for V 99" }));
    expect(await screen.findByRole("dialog", { name: "Sign in" })).toBeInTheDocument();
    const pending = JSON.parse(sessionStorage.getItem(PENDING) ?? "null");
    expect(pending).toMatchObject({ service: "whatsapp", country: "nigeria", credits: 99 });
    expect(pending.key).toBeTruthy();

    await userEvent.type(screen.getByLabelText("Email"), "ada@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "password123");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/numbers/?id=o1"));
    const orders = m.calls.filter((c) => c.method === "POST" && c.path === "/v1/orders");
    expect(orders).toHaveLength(1);
    expect(orders[0].body).toEqual({ service: "whatsapp", country: "nigeria", credits: 99, idempotency_key: pending.key });
    expect(sessionStorage.getItem(PENDING)).toBeNull();
    expect(await screen.findByText("Number ready")).toBeInTheDocument();
  });

  it("a pending buy survives a reload and is bought once", async () => {
    setHint(true);
    sessionStorage.setItem(PENDING, JSON.stringify({ service: "telegram", country: "nigeria", credits: 120, key: "k-123" }));
    const m = mockFetch({
      "POST /v1/auth/refresh": refreshed,
      "GET /v1/me": { body: me },
      "POST /v1/orders": { status: 201, body: { id: "o2", status: "active" } },
    });
    renderShop(true);
    await waitFor(() => expect(push).toHaveBeenCalledWith("/numbers/?id=o2"));
    await new Promise((r) => setTimeout(r, 30));
    const orders = m.calls.filter((c) => c.method === "POST" && c.path === "/v1/orders");
    expect(orders).toHaveLength(1);
    expect(orders[0].body).toMatchObject({ idempotency_key: "k-123" });
    expect(sessionStorage.getItem(PENDING)).toBeNull();
  });

  it("a price change shows the new price and doesn't buy", async () => {
    setHint(true);
    mockFetch({
      "POST /v1/auth/refresh": refreshed,
      "GET /v1/me": { body: me },
      "GET /v1/catalog/services/whatsapp/countries": waCountries,
      "POST /v1/orders": { status: 409, body: { error: { code: "price_changed", message: "The price changed.", current_credits: 120 } } },
    });
    renderShop();
    await pickWhatsApp();
    await userEvent.click(within(rowOf("Nigeria")).getByRole("button", { name: "Buy for V 99" }));
    expect(await screen.findByText("The price changed to V 120. Tap Buy again.")).toBeInTheDocument();
    expect(within(rowOf("Nigeria")).getByRole("button", { name: "Buy for V 120" })).toBeInTheDocument();
    expect(push).not.toHaveBeenCalled();
  });

  it("not enough vCredits goes to the wallet", async () => {
    setHint(true);
    mockFetch({
      "POST /v1/auth/refresh": refreshed,
      "GET /v1/me": { body: me },
      "GET /v1/catalog/services/whatsapp/countries": waCountries,
      "POST /v1/orders": { status: 402, body: { error: { code: "insufficient_credits", message: "Not enough vCredits.", balance: 10 } } },
    });
    renderShop();
    await pickWhatsApp();
    await userEvent.click(within(rowOf("United States")).getByRole("button", { name: "Buy for V 302" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/wallet/"));
    expect(screen.getByText("Not enough vCredits")).toBeInTheDocument();
  });
  it("lists the eight countries with the most numbers; View all shows every country A to Z", async () => {
    mockFetch({});
    renderPanel({ countries: twelve });
    const shown = screen.getAllByRole("button", { name: /^Land/ });
    expect(shown).toHaveLength(8);
    expect(shown[0]).toHaveAccessibleName(/Land L/);
    expect(screen.queryByRole("button", { name: /Land D/ })).toBeNull();

    await userEvent.click(screen.getByRole("button", { name: "View all 12 countries" }));
    expect(screen.getByRole("heading", { name: "All countries" })).toBeInTheDocument();
    const all = screen.getAllByRole("button", { name: /^Land/ });
    expect(all).toHaveLength(12);
    expect(all[0]).toHaveAccessibleName(/Land A/);

    await userEvent.click(screen.getByRole("button", { name: "Back" }));
    expect(screen.getByRole("heading", { name: "Buy a number" })).toBeInTheDocument();
  });

  it("searching still finds a country outside the top eight", async () => {
    mockFetch({ "GET /v1/catalog/services": { body: { services: [] } } });
    renderPanel({ countries: twelve });
    await userEvent.type(screen.getByRole("searchbox"), "Land C");
    expect(screen.getByRole("button", { name: /Land C/ })).toBeInTheDocument();
  });

  it("View all apps lists every app from the build file; search narrows it and a pick opens its countries", async () => {
    const m = mockFetch({
      "GET /apps.json": { body: { apps: [{ slug: "whatsapp", name: "WhatsApp", from: 99 }, { slug: "zoho", name: "Zoho", from: 40 }] } },
      "GET /v1/catalog/services/zoho/countries": waCountries,
    });
    renderPanel();
    await userEvent.click(screen.getByRole("button", { name: "View all apps" }));
    expect(screen.getByRole("heading", { name: "All apps" })).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: /Zoho/ })).toHaveTextContent("V 40");
    expect(screen.getByText("2 apps and websites")).toBeInTheDocument();

    await userEvent.type(screen.getByRole("searchbox"), "zo");
    expect(screen.queryByRole("button", { name: /WhatsApp/ })).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: /Zoho/ }));
    expect(await screen.findByText("United States")).toBeInTheDocument();
    expect(m.calls.filter((c) => c.path === "/apps.json")).toHaveLength(1);
  });

  it("All apps offers a retry when the list can't load", async () => {
    mockFetch({});
    renderPanel();
    await userEvent.click(screen.getByRole("button", { name: "View all apps" }));
    expect(await screen.findByText(/Couldn.t load the apps/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("with local prices, each vCredit price says what it's worth in the visitor's money", async () => {
    mockFetch({ "GET /v1/packs": { body: naira150 }, "GET /v1/catalog/services/whatsapp/countries": waCountries });
    renderPanel({ localPrices: true });
    // 99 credits at ₦200 per 150.
    expect(await within(screen.getByRole("button", { name: /WhatsApp/ })).findByText("≈ ₦132")).toBeInTheDocument();
    await pickWhatsApp();
    expect(within(rowOf("United States")).getByText("≈ ₦403")).toBeInTheDocument();
    expect(within(rowOf("United States")).getByRole("button", { name: "Buy for V 302" })).toBeInTheDocument();
  });

  it("without local prices there's no equivalent and no packs request", async () => {
    const m = mockFetch({ "GET /v1/packs": { body: naira150 } });
    renderPanel();
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByText(/≈/)).toBeNull();
    expect(m.calls.some((c) => c.path === "/v1/packs")).toBe(false);
  });
});
